package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

var (
	requestIDPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	traceparentPattern = regexp.MustCompile(`^00-([0-9a-f]{32})-[0-9a-f]{16}-[0-9a-f]{2}$`)
	clientValuePattern = regexp.MustCompile(`^[A-Za-z0-9 ._+-]{1,64}$`)
)

// clientFields are the log fields that the CLI sends with each request.
var clientFields = []struct{ header, field string }{
	{"X-AgentCity-Version", "cli_version"},
	{"X-AgentCity-OS", "os"},
	{"X-AgentCity-OS-Version", "os_version"},
	{"X-AgentCity-Arch", "arch"},
	{"X-AgentCity-Command", "command"},
}

// recorder remembers the status of a response.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Hijack hands the connection to a WebSocket.
func (r *recorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(r.ResponseWriter).Hijack()
}

// Unwrap lets http.ResponseController reach the connection.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// requestInfo is what a handler learns about a request, for the line that is
// logged when it ends.
type requestInfo struct{ userID, cityID string }

type infoKey struct{}

// infoOf returns the request's info. Outside a request it is a throwaway.
func infoOf(ctx context.Context) *requestInfo {
	if info, ok := ctx.Value(infoKey{}).(*requestInfo); ok {
		return info
	}
	return &requestInfo{}
}

func (i *requestInfo) fields() []zap.Field {
	var fields []zap.Field
	if i.userID != "" {
		fields = append(fields, zap.String("user_id", i.userID))
	}
	if i.cityID != "" {
		fields = append(fields, zap.String("city_id", i.cityID))
	}
	return fields
}

// instrument gives each request its ids and logger, turns a panic into a 500,
// and logs the outcome. Query strings and bodies are never logged.
func instrument(log *zap.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx := requestContext(log, r)
		requestID := r.Header.Get("X-Request-Id")
		if !requestIDPattern.MatchString(requestID) {
			requestID = randomHex(16)
		}
		ctx = logging.WithRequestID(ctx, requestID)
		info := &requestInfo{}
		r = r.WithContext(context.WithValue(ctx, infoKey{}, info))

		header := w.Header()
		header.Set("X-Request-Id", requestID)
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")

		route := routeOf(next, r)
		rec := &recorder{ResponseWriter: w}
		defer func() {
			if failure := recover(); failure != nil {
				if err, ok := failure.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(failure)
				}
				logging.FromContext(ctx).Error("server.panic", zap.String("event", "server.panic"),
					zap.String("panic", fmt.Sprint(failure)), zap.Stack("stack"))
				if rec.status == 0 {
					writeError(rec, http.StatusInternalServerError, "internal", "something went wrong")
				} else {
					// Part of an answer has gone. Ending it normally would pass it off
					// as the whole, so the connection is dropped instead.
					defer panic(http.ErrAbortHandler)
				}
			}
			logRequest(logging.FromContext(ctx).With(info.fields()...), r.Method, route, rec.status, time.Since(start))
		}()
		next.ServeHTTP(rec, r)
	})
}

// requestContext carries the trace ids and a logger that names the client.
func requestContext(log *zap.Logger, r *http.Request) context.Context {
	var fields []zap.Field
	for _, c := range clientFields {
		if v := r.Header.Get(c.header); clientValuePattern.MatchString(v) {
			fields = append(fields, zap.String(c.field, v))
		}
	}
	traceID := randomHex(16)
	if m := traceparentPattern.FindStringSubmatch(r.Header.Get("Traceparent")); m != nil {
		traceID = m[1]
	}
	return logging.WithTrace(logging.IntoContext(r.Context(), log.With(fields...)), traceID, randomHex(8))
}

// routeOf names the pattern that serves r, which is safe to log.
func routeOf(next http.Handler, r *http.Request) string {
	mux, ok := next.(interface {
		Handler(*http.Request) (http.Handler, string)
	})
	if !ok {
		return ""
	}
	_, pattern := mux.Handler(r)
	if _, path, found := strings.Cut(pattern, " "); found {
		return path
	}
	return pattern
}

func logRequest(log *zap.Logger, method, route string, status int, took time.Duration) {
	if status == 0 {
		status = http.StatusOK
	}
	fields := []zap.Field{
		zap.String("event", "server.request_completed"), zap.String("method", method),
		zap.String("route", route), zap.Int("status_code", status), zap.Int64("duration_ms", took.Milliseconds()),
	}
	switch {
	case status >= http.StatusInternalServerError:
		log.Error("server.request_completed", fields...)
	case route == "/healthz":
		log.Debug("server.request_completed", fields...) // health checks arrive every few seconds
	default:
		log.Info("server.request_completed", fields...)
	}
}

// randomHex returns 2n random hex digits.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // documented never to fail on supported systems
	return hex.EncodeToString(b)
}
