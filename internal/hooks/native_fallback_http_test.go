package hooks

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/protocol"
)

type demoHub struct {
	payloads []string
}

func (h *demoHub) Broadcast(env protocol.Envelope) error {
	b, _ := json.Marshal(env)
	h.payloads = append(h.payloads, string(b))
	return nil
}

func TestNativeFallbackHTTPDispatch(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "codex.go"), []byte("package x\n"), 0o644))
	n := DefaultNormalizer(Options{Root: root, CityID: "demo-city"})
	hub := &demoHub{}
	h := NewHandler(HandlerOptions{Normalizer: n, Hub: hub, CityID: "demo-city"})
	mux := http.NewServeMux()
	mux.Handle("/hooks/", h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	posts := []struct {
		agent string
		body  string
	}{
		{"codex", `{"hook_event_name":"PreToolUse","session_id":"demo-codex","cwd":"` + root + `","tool_name":"apply_patch","tool_input":{"patch":"*** Update File: codex.go\n*** Move to: moved.go\n"}}`},
		{"antigravity", `{"hook_event_name":"PreToolUse","session_id":"demo-ag","cwd":"` + root + `","tool_name":"write_to_file","tool_input":{"TargetFile":"codex.go"}}`},
		{"cursor", `{"version":1,"event":"afterFileEdit","session_id":"demo-cursor","cwd":"` + root + `","file_path":"codex.go"}`},
	}
	for _, p := range posts {
		resp, err := http.Post(srv.URL+"/hooks/"+p.agent, "application/json", strings.NewReader(p.body))
		require.NoError(t, err)
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		t.Logf("POST /hooks/%s -> %d %s", p.agent, resp.StatusCode, bytes.TrimSpace(b))
		require.Equal(t, http.StatusAccepted, resp.StatusCode)
	}
	require.Len(t, hub.payloads, 3)
	for i, p := range hub.payloads {
		t.Logf("broadcast[%d]: %s", i+1, p)
	}
	require.NotEmpty(t, CodexHooksJSON)
	require.NotEmpty(t, AntigravityHooksJSON)
	require.NotEmpty(t, CursorHooksJSON)
	t.Logf("embedded: codex=%d antigravity=%d cursor=%d", len(CodexHooksJSON), len(AntigravityHooksJSON), len(CursorHooksJSON))
}
