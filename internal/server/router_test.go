package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func testDeps() (Deps, *observer.ObservedLogs) {
	core, logs := observer.New(zap.DebugLevel)
	return Deps{Log: zap.New(core), Mongo: pinger{}, Redis: pinger{}, Limiter: &counting{}}, logs
}

func serve(h http.Handler, method, target string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthzReportsEachDependency(t *testing.T) {
	deps, _ := testDeps()
	rec := serve(NewHandler(deps), http.MethodGet, "/healthz")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	down := errors.New("dial tcp: secret-host refused")
	for name, change := range map[string]func(*Deps){
		"mongodb": func(d *Deps) { d.Mongo = pinger{down} },
		"redis":   func(d *Deps) { d.Redis = pinger{down} },
	} {
		deps, logs := testDeps()
		change(&deps)
		rec := serve(NewHandler(deps), http.MethodGet, "/healthz")
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.JSONEq(t, `{"status":"unavailable","failed":["`+name+`"]}`, rec.Body.String())
		assert.Equal(t, 1, logs.FilterMessage("server.dependency_down").Len())
	}
}

// hung answers only when its caller gives up.
type hung struct{}

func (hung) Ping(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// aware fails, as a real client does, once its context has ended.
type aware struct{}

func (aware) Ping(ctx context.Context) error { return ctx.Err() }

func TestAHungDependencyDoesNotTakeTheOtherWithIt(t *testing.T) {
	deps, _ := testDeps()
	deps.Mongo, deps.Redis = hung{}, aware{}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	rec := httptest.NewRecorder()
	NewHandler(deps).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil).WithContext(ctx))
	assert.JSONEq(t, `{"status":"unavailable","failed":["mongodb"]}`, rec.Body.String())
}

func TestEveryRequestIsLoggedWithItsClient(t *testing.T) {
	deps, logs := testDeps()
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/nothing?code=oauth-secret",
		"X-Request-Id", "req-7",
		"Traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01",
		"X-AgentCity-Version", "0.4.0", "X-AgentCity-OS", "darwin",
		"X-AgentCity-Arch", "arm64", "X-AgentCity-Command", "daemon run")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":{"code":"not_found","message":"no such endpoint"}}`, rec.Body.String())
	assert.Equal(t, "req-7", rec.Header().Get("X-Request-Id"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))

	entry := logs.FilterMessage("server.request_completed").All()
	require.Len(t, entry, 1)
	fields := entry[0].ContextMap()
	for key, want := range map[string]any{
		"request_id": "req-7", "trace_id": "0af7651916cd43dd8448eb211c80319c",
		"cli_version": "0.4.0", "os": "darwin", "arch": "arm64", "command": "daemon run",
		"method": "GET", "route": "/v1/", "status_code": int64(404),
	} {
		assert.Equal(t, want, fields[key], key)
	}
	assert.Regexp(t, `^[0-9a-f]{16}$`, fields["span_id"])
	assert.NotEqual(t, "b7ad6b7169203331", fields["span_id"])
	assert.Contains(t, fields, "duration_ms")
	assert.NotContains(t, fmt.Sprint(fields), "oauth-secret")
}

func TestRequestHeadersThatLookWrongAreReplacedOrDropped(t *testing.T) {
	deps, logs := testDeps()
	rec := serve(NewHandler(deps), http.MethodGet, "/healthz",
		"X-Request-Id", strings.Repeat("a", 200), "Traceparent", "junk",
		"X-AgentCity-OS", "dar\"win", "X-AgentCity-Command", strings.Repeat("x", 65))
	id := rec.Header().Get("X-Request-Id")
	assert.Regexp(t, `^[0-9a-f]{32}$`, id)
	fields := logs.FilterMessage("server.request_completed").All()[0].ContextMap()
	assert.Equal(t, id, fields["request_id"])
	assert.Regexp(t, `^[0-9a-f]{32}$`, fields["trace_id"])
	assert.NotContains(t, fields, "os")
	assert.NotContains(t, fields, "command")
}

func TestAPanicBecomesA500AndIsLogged(t *testing.T) {
	deps, logs := testDeps()
	h := instrument(deps.Log, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		logging.FromContext(r.Context()).Info("inside")
		panic("boom")
	}))
	rec := serve(h, http.MethodGet, "/v1/x")
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "boom")
	require.Equal(t, 1, logs.FilterMessage("server.panic").Len())
	assert.Equal(t, int64(500), logs.FilterMessage("server.request_completed").All()[0].ContextMap()["status_code"])
	assert.NotEmpty(t, logs.FilterMessage("inside").All()[0].ContextMap()["request_id"])
}

func TestAPanicHalfWayThroughAnAnswerBreaksItOff(t *testing.T) {
	deps, logs := testDeps()
	srv := httptest.NewServer(instrument(deps.Log, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"buildings":[`))
		_ = http.NewResponseController(w).Flush()
		panic("boom")
	})))
	defer srv.Close()
	res, err := http.Get(srv.URL) // #nosec G107 -- local test server
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	_, err = io.ReadAll(res.Body)
	require.Error(t, err, "a cut off answer must not look complete")
	require.Eventually(t, func() bool { return logs.FilterMessage("server.request_completed").Len() == 1 },
		time.Second, 10*time.Millisecond)
	assert.Equal(t, 1, logs.FilterMessage("server.panic").Len())
}

func TestAnAbortedHandlerStaysAborted(t *testing.T) {
	deps, _ := testDeps()
	h := instrument(deps.Log, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	assert.PanicsWithValue(t, http.ErrAbortHandler, func() { serve(h, http.MethodGet, "/") })
}
