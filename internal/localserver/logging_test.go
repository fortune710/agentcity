package localserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestListenLogsStartedAndRequestID(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	srv := startServer(t, Options{Port: 0})
	require.NotEmpty(t, logs.FilterMessage("localserver.started").All())

	req, err := http.NewRequest(http.MethodGet, srv.URL()+"/healthz", nil)
	require.NoError(t, err)
	req.Header.Set("X-Request-ID", "req-from-client")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, "req-from-client", res.Header.Get("X-Request-ID"))
}

func TestClientLogsEndpointRelaysStructuredEvent(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	srv := startServer(t, Options{Port: 0})
	payload := map[string]any{
		"event":       "renderer.scene_initialized",
		"renderer":    "webgl2",
		"browser":     "chromium",
		"session_id":  "sess-ui",
		"city_id":     "city-ui",
		"duration_ms": 12,
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	res, err := http.Post(srv.URL()+"/api/client-logs", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusAccepted, res.StatusCode)

	require.NotEmpty(t, logs.FilterMessage("renderer.scene_initialized").All())
	entry := logs.FilterMessage("renderer.scene_initialized").All()[0]
	got := map[string]string{}
	for _, f := range entry.Context {
		got[f.Key] = f.String
	}
	assert.Equal(t, "webgl2", got["renderer"])
	assert.Equal(t, "city-ui", got["city_id"])
}

func TestClientLogsRejectsForeignOriginAndOversizedBody(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	srv := startServer(t, Options{Port: 0})
	req, err := http.NewRequest(http.MethodPost, srv.URL()+"/api/client-logs", bytes.NewReader([]byte(`{"event":"inject"}`)))
	require.NoError(t, err)
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusForbidden, res.StatusCode)
	assert.Empty(t, logs.FilterMessage("inject").All())

	huge := `{"event":"big","note":"` + string(bytes.Repeat([]byte("a"), 70<<10)) + `"}`
	over, err := http.Post(srv.URL()+"/api/client-logs", "application/json", bytes.NewReader([]byte(huge)))
	require.NoError(t, err)
	defer func() { _ = over.Body.Close() }()
	assert.Equal(t, http.StatusRequestEntityTooLarge, over.StatusCode)
}

func TestClientLogsIgnoresReservedFields(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	srv := startServer(t, Options{Port: 0})
	body, err := json.Marshal(map[string]any{
		"event":       "renderer.scene_initialized",
		"city_id":     "city-ui",
		"request_id":  "spoofed",
		"cli_version": "spoofed",
		"level":       "error",
	})
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, srv.URL()+"/api/client-logs", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", "req-real")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusAccepted, res.StatusCode)

	entry := logs.FilterMessage("renderer.scene_initialized").All()[0]
	got := map[string]string{}
	for _, f := range entry.Context {
		got[f.Key] = f.String
	}
	assert.Equal(t, "city-ui", got["city_id"])
	assert.Equal(t, "req-real", got["request_id"])
	assert.NotEqual(t, "spoofed", got["cli_version"])
	assert.NotEqual(t, "error", entry.Level.String())
}

func TestClientLogsRejectsBadRequests(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	res, err := http.Get(srv.URL() + "/api/client-logs")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)

	bad, err := http.Post(srv.URL()+"/api/client-logs", "application/json", bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	defer func() { _ = bad.Body.Close() }()
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode)
}

func TestWSConnectLogsEvent(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	srv := startServer(t, Options{Port: 0})
	ctx := context.Background()
	conn := dialWS(ctx, t, srv, originFor(srv))
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })
	_ = readEnvelope(ctx, t, conn)

	require.NotEmpty(t, logs.FilterMessage("localserver.ws_connected").All())
}
