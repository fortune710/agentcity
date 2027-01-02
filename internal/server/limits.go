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
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

const (
	maxBodyBytes    = 4 << 20  // as sent
	maxDecodedBytes = 16 << 20 // after decompression

	requestsPerWindow = 300
	requestWindow     = time.Minute
	limiterTimeout    = time.Second
)

// readJSON decodes a request body of JSON, plain or gzipped, into v. When it
// cannot, it answers the request and returns false. Requiring the content type
// also keeps plain HTML forms from posting to the API.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "send application/json")
		return false
	}
	body := io.Reader(http.MaxBytesReader(w, r.Body, maxBodyBytes))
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
	raw, err := io.ReadAll(io.LimitReader(body, maxDecodedBytes+1))
	switch {
	case err != nil:
		badBody(w, err)
	case len(raw) > maxDecodedBytes:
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
}

func (l limited) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/v1/") {
		wait, err := l.limiter.Allow(r.Context(), clientAddress(r))
		switch {
		case err != nil: // better to serve than to be down with Redis
			logging.FromContext(r.Context()).Warn("server.ratelimit_unavailable",
				zap.String("event", "server.ratelimit_unavailable"), zap.Error(err))
		case wait > 0:
			seconds := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			logging.FromContext(r.Context()).Info("ratelimit.throttled",
				zap.String("event", "ratelimit.throttled"), zap.Int("retry_after_s", seconds))
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
			return
		}
	}
	l.ServeMux.ServeHTTP(w, r)
}

// clientAddress tells clients apart for rate limiting. X-Forwarded-For is only
// believed from a proxy on a private network, and only for the hop it added.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
			ip = last
		}
	}
	ip = ip.Unmap()
	if ip.Is6() {
		if prefix, err := ip.Prefix(64); err == nil { // one customer holds a /64
			ip = prefix.Addr()
		}
	}
	return ip.String()
}
