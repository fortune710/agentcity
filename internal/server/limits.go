package server

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// bodyLimit bounds one request body, as sent and after decompression.
type bodyLimit struct {
	sent    int64
	decoded int
}

// smallBody is what a route takes unless it says otherwise, so that an
// anonymous or careless request cannot make the server hold much.
var smallBody = bodyLimit{sent: 64 << 10, decoded: 64 << 10}

const (
	requestsPerWindow = 300
	signInsPerWindow  = 20
	requestWindow     = time.Minute
	limiterTimeout    = time.Second
)

// readJSON decodes a small request body of JSON into v, like readBody.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readBody(w, r, v, smallBody)
}

// readBody decodes a request body of JSON, plain or gzipped, into v. When it
// cannot, it answers the request and returns false. Requiring the content type
// also keeps plain HTML forms from posting to the API.
func readBody(w http.ResponseWriter, r *http.Request, v any, limit bodyLimit) bool {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "send application/json")
		return false
	}
	body := io.Reader(http.MaxBytesReader(w, r.Body, limit.sent))
	switch r.Header.Get("Content-Encoding") {
	case "", "identity":
	case "gzip":
		zr, err := gzip.NewReader(body)
		if err != nil {
			badBody(w, err)
			return false
		}
		defer func() { _ = zr.Close() }()
		body = zr
	default:
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_encoding", "use gzip or no encoding")
		return false
	}
	// One byte over the limit is enough to know, however far it would go on.
	raw, err := io.ReadAll(io.LimitReader(body, int64(limit.decoded)+1))
	switch {
	case err != nil:
		badBody(w, err)
	case len(raw) > limit.decoded:
		tooLarge(w)
	case json.Unmarshal(raw, v) != nil:
		writeError(w, http.StatusBadRequest, "bad_request", "the body is not the expected JSON")
	default:
		return true
	}
	return false
}

func badBody(w http.ResponseWriter, err error) {
	var over *http.MaxBytesError
	if errors.As(err, &over) {
		tooLarge(w)
		return
	}
	writeError(w, http.StatusBadRequest, "bad_request", "the body could not be read")
}

func tooLarge(w http.ResponseWriter) {
	writeError(w, http.StatusRequestEntityTooLarge, "too_large", "the request body is too large")
}

// Limiter decides whether a client may make another request.
type Limiter interface {
	// Allow counts one request for key. A wait above zero means it is one too
	// many, and when to try again.
	Allow(ctx context.Context, key string) (wait time.Duration, err error)
}

// redisLimiter counts requests in Redis, so that all servers share one count.
type redisLimiter struct {
	client *redis.Client
	limit  int64
	window time.Duration
}

func (l redisLimiter) Allow(ctx context.Context, key string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, limiterTimeout)
	defer cancel()
	key = "agentcity:ratelimit:" + key
	pipe := l.client.TxPipeline()
	count := pipe.Incr(ctx, key)
	pipe.ExpireNX(ctx, key, l.window) // the first request starts the window
	left := pipe.PTTL(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("count request: %w", err)
	}
	if count.Val() <= l.limit {
		return 0, nil
	}
	return max(left.Val(), time.Millisecond), nil
}

// limited turns away clients that ask the API too often.
type limited struct {
	*http.ServeMux
	limiter Limiter
	proxies []netip.Prefix
	warn    *sync.Once
}

func (l limited) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/v1/") {
		l.warnOfUnnamedProxy(r)
		if throttled(w, r, l.limiter, "address", clientAddress(r, l.proxies)) {
			return
		}
	}
	l.ServeMux.ServeHTTP(w, r)
}

// throttled counts a request for key and, when it is one too many, answers it.
// scope says what kind of limit it is.
func throttled(w http.ResponseWriter, r *http.Request, limiter Limiter, scope, key string) bool {
	wait, err := limiter.Allow(r.Context(), key)
	switch {
	case err != nil: // better to serve than to be down with Redis
		logging.FromContext(r.Context()).Warn("server.ratelimit_unavailable",
			zap.String("event", "server.ratelimit_unavailable"), zap.Error(err))
	case wait > 0:
		seconds := int(math.Ceil(wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		logging.FromContext(r.Context()).Info("ratelimit.throttled",
			zap.String("event", "ratelimit.throttled"), zap.String("scope", scope), zap.Int("retry_after_s", seconds))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
		return true
	}
	return false
}

// warnOfUnnamedProxy reports, once, what looks like a proxy that
// TRUSTED_PROXIES leaves out: everyone behind it then shares one limit.
func (l limited) warnOfUnnamedProxy(r *http.Request) {
	peer, ok := peerAddress(r)
	if !ok || !peer.IsPrivate() || trusted(peer, l.proxies) || r.Header.Get("X-Forwarded-For") == "" {
		return
	}
	l.warn.Do(func() {
		logging.FromContext(r.Context()).Warn("server.forwarded_header_ignored",
			zap.String("event", "server.forwarded_header_ignored"), zap.String("peer", peer.String()),
			zap.String("detail", "set TRUSTED_PROXIES if this is the proxy"))
	})
}

func peerAddress(r *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	return ip.Unmap(), err == nil
}

func trusted(ip netip.Addr, proxies []netip.Prefix) bool {
	return slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// clientAddress tells clients apart for rate limiting. X-Forwarded-For is only
// believed from a named proxy, and only for the hop it added.
func clientAddress(r *http.Request, proxies []netip.Prefix) string {
	ip, ok := peerAddress(r)
	if !ok {
		return r.RemoteAddr
	}
	if trusted(ip, proxies) {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
			ip = last.Unmap()
		}
	}
	if ip.Is6() {
		if prefix, err := ip.Prefix(64); err == nil { // one customer holds a /64
			ip = prefix.Addr()
		}
	}
	return ip.String()
}
