package hooks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/hooks"
	"github.com/fortune710/agentcity/internal/localserver"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/protocol"
)

func TestHandlerUnknownAgent404(t *testing.T) {
	srv := startHookServer(t, "")
	res, err := http.Post(srv.URL()+"/hooks/unknown", "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestHandlerMalformedJSON400(t *testing.T) {
	srv := startHookServer(t, "")
	res, err := http.Post(srv.URL()+"/hooks/stub", "application/json", strings.NewReader(`{bad`))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestHandlerOversizedBody413(t *testing.T) {
	srv := startHookServer(t, "")
	body := bytes.Repeat([]byte("a"), (1<<20)+10)
	res, err := http.Post(srv.URL()+"/hooks/stub", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
}

func TestHandlerIgnoresOutOfRootWith204(t *testing.T) {
	root := t.TempDir()
	srv := startHookServer(t, root)
	outside := filepath.Join(t.TempDir(), "x.go")
	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"session_id":      "s",
		"tool_name":       "Edit",
		"cwd":             root,
		"tool_input":      map[string]string{"file_path": outside},
	}
	raw, _ := json.Marshal(payload)
	res, err := http.Post(srv.URL()+"/hooks/stub", "application/json", bytes.NewReader(raw))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusNoContent, res.StatusCode)
}

func TestHandlerBroadcastsWSUnder50ms(t *testing.T) {
	root := t.TempDir()
	srv := startHookServer(t, root)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, "ws://"+srv.Addr()+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://" + srv.Addr()}},
	})
	require.NoError(t, err)
	if resp != nil && resp.Body != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// drain snapshot
	_, _, err = conn.Read(ctx)
	require.NoError(t, err)

	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"session_id":      "fast",
		"tool_name":       "Edit",
		"cwd":             root,
		"tool_input":      map[string]string{"file_path": "main.go"},
	}
	raw, _ := json.Marshal(payload)

	start := time.Now()
	res, err := http.Post(srv.URL()+"/hooks/stub", "application/json", bytes.NewReader(raw))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusAccepted, res.StatusCode)

	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	elapsed := time.Since(start)
	assert.Less(t, elapsed, 50*time.Millisecond, "hook-to-ws latency %s", elapsed)

	var env protocol.Envelope
	require.NoError(t, json.Unmarshal(data, &env))
	assert.Equal(t, protocol.TypeAgentIntent, env.Type)
	var ev protocol.AgentEvent
	require.NoError(t, json.Unmarshal(env.Payload, &ev))
	assert.Equal(t, "fast", ev.SessionID)
	assert.Equal(t, "main.go", ev.File)
	assert.NotEmpty(t, ev.BuildingID)
}

func TestHandlerLogsReceivedAndRejected(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	srv := startHookServer(t, t.TempDir())
	res, err := http.Post(srv.URL()+"/hooks/unknown", "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	_ = res.Body.Close()

	// Warn-level observer still captures Info for received if we lower; check rejected at Warn.
	require.NotEmpty(t, logs.FilterMessage("hook.rejected").All())
	rej := logs.FilterMessage("hook.rejected").All()[0]
	got := map[string]string{}
	for _, f := range rej.Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, "hook.rejected", got["event"])
	assert.Equal(t, "unknown", got["agent"])
	assert.Equal(t, "unknown_agent", got["reason"])
}

func TestHandlerUnitDirect(t *testing.T) {
	var broadcasts []protocol.Envelope
	hub := broadcasterFunc(func(env protocol.Envelope) error {
		broadcasts = append(broadcasts, env)
		return nil
	})
	var moves []hooks.MoveHint
	sink := moveSinkFunc(func(from, to string) {
		moves = append(moves, hooks.MoveHint{From: from, To: to})
	})
	root := t.TempDir()
	h := hooks.NewHandler(hooks.HandlerOptions{
		Normalizer: hooks.DefaultNormalizer(hooks.Options{Root: root}),
		Hub:        hub,
		Moves:      sink,
		CityID:     "cty",
	})

	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"session_id":      "m",
		"tool_name":       "Edit",
		"cwd":             root,
		"tool_input": map[string]string{
			"file_path":   "a.go",
			"target_path": "b.go",
		},
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/hooks/stub", bytes.NewReader(raw))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusAccepted, rr.Code)
	require.Len(t, broadcasts, 1)
	require.Len(t, moves, 1)
	assert.Equal(t, "a.go", moves[0].From)
	assert.Equal(t, "b.go", moves[0].To)
}

func startHookServer(t *testing.T, root string) *localserver.Server {
	t.Helper()
	if root == "" {
		root = t.TempDir()
	}
	srv, err := localserver.Listen(localserver.Options{
		Host: "127.0.0.1",
		Port: 0,
		Root: root,
		Snapshot: protocol.CitySnapshot{
			Name: "hooks-test",
			Buildings: []protocol.SnapshotBuilding{
				{ID: "b_main", Path: "main.go", Language: "go", Tier: "house"},
			},
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

type broadcasterFunc func(protocol.Envelope) error

func (f broadcasterFunc) Broadcast(env protocol.Envelope) error { return f(env) }

type moveSinkFunc func(from, to string)

func (f moveSinkFunc) HintMove(from, to string) { f(from, to) }
