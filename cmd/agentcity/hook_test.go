package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestHookCLIPostsToLocalServer(t *testing.T) {
	var gotPath string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	payload := []byte(`{"hook_event_name":"PreToolUse","session_id":"s","tool_name":"file.modify","tool_input":{"file_path":"a.go"}}`)
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetIn(bytes.NewReader(payload))
	cmd.SetArgs([]string{"hook", "portable", "--port", portFromURL(srv.URL), "--telemetry=off"})
	start := time.Now()
	require.NoError(t, cmd.Execute())
	assert.Less(t, time.Since(start), 250*time.Millisecond)
	assert.Equal(t, "/hooks/portable", gotPath)
	assert.JSONEq(t, string(payload), string(gotBody))
	// Agent Plugins 1.1 treats any stdout other than a result object as invalid; {} is not "no opinion".
	assert.Empty(t, stdout.String())

	entries := logs.FilterMessage("hook.dispatched_cli").All()
	require.NotEmpty(t, entries)
	got := map[string]string{}
	for _, f := range entries[len(entries)-1].Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, "hook.dispatched_cli", got["event"])
	assert.Equal(t, "portable", got["agent"])
}

func TestHookCLIExitsZeroWhenOffline(t *testing.T) {
	logging.ResetDefaultForTest()
	t.Cleanup(logging.ResetDefaultForTest)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CI", "true")
	t.Setenv("AGENTCITY_TELEMETRY", "off")

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetIn(bytes.NewReader([]byte(`{"hook_event_name":"Stop","session_id":"offline"}`)))
	cmd.SetArgs([]string{"hook", "portable", "--port", "1", "--telemetry=off"})
	start := time.Now()
	err := cmd.Execute()
	elapsed := time.Since(start)
	require.NoError(t, err)
	assert.Less(t, elapsed, 250*time.Millisecond, "offline hook must return quickly, took %s", elapsed)
}

func TestHookDefaultsToPortableAgent(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetIn(bytes.NewReader([]byte(`{"hook_event_name":"Stop","session_id":"d"}`)))
	cmd.SetArgs([]string{"hook", "--port", portFromURL(srv.URL), "--telemetry=off"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, "/hooks/portable", gotPath)
}

func portFromURL(url string) string {
	for i := len(url) - 1; i >= 0; i-- {
		if url[i] == ':' {
			return url[i+1:]
		}
	}
	return "4747"
}

// Command hooks answer on stdout; Cursor blocks a preToolUse action whose reply does not match its schema.
func TestHookRepliesWithNoOpinionResult(t *testing.T) {
	cases := []struct{ name, agent, payload, want string }{
		{"cursor pre tool", "cursor", `{"hook_event_name":"preToolUse"}`, `{"permission":"allow"}`},
		{"cursor unreadable", "cursor", `not json`, `{"permission":"allow"}`},
		{"cursor after edit", "cursor", `{"hook_event_name":"afterFileEdit"}`, `{}`},
		{"cursor post tool", "cursor", `{"hook_event_name":"postToolUse"}`, `{}`},
		{"cursor stop", "cursor", `{"event":"stop"}`, `{}`},
		{"codex stop", "codex", `{"hook_event_name":"Stop"}`, `{}`},
		{"antigravity pre tool", "antigravity", `{"hookEventName":"PreToolUse"}`, `{}`},
		{"portable", "portable", `{"hook_event_name":"Stop"}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout := &bytes.Buffer{}
			cmd := NewRootCmd(stdout, &bytes.Buffer{})
			cmd.SetIn(strings.NewReader(tc.payload))
			cmd.SetArgs([]string{"hook", tc.agent, "--port", "1", "--telemetry=off"})
			require.NoError(t, cmd.Execute())
			assert.Equal(t, tc.want, strings.TrimSpace(stdout.String()))
		})
	}
}
