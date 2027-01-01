package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestCursorContractFixtures(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{CursorAdapter{}}})
	cases := []struct {
		file        string
		wantType    string
		wantFile    string
		wantSession string
	}{
		{"cursor_pre_edit.json", TypeIntent, "internal/hooks/cursor.go", "cursor_sess_1"},
		{"cursor_after_edit.json", TypeEdited, "README.md", "cursor_sess_2"},
		{"cursor_stop.json", TypeIdle, "", "cursor_sess_3"},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw := mustRewriteCwd(t, filepath.Join("testdata", tc.file), root)
			evs, _, err := n.Normalize(AgentCursor, raw)
			require.NoError(t, err)
			require.Len(t, evs, 1)
			assert.Equal(t, tc.wantType, evs[0].Type)
			assert.Equal(t, AgentCursor, evs[0].Agent)
			assert.Equal(t, tc.wantSession, evs[0].SessionID)
			if tc.wantFile != "" {
				assert.Equal(t, tc.wantFile, evs[0].File)
				assert.NotEmpty(t, evs[0].BuildingID)
			}
		})
	}
}

func TestCursorEventNameAliases(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{CursorAdapter{}}})
	payload := map[string]any{
		"version":    1,
		"event":      "postToolUse",
		"session_id": "alias",
		"cwd":        root,
		"tool_name":  "Write",
		"file_path":  "alias.go",
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	evs, _, err := n.Normalize(AgentCursor, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, TypeEdited, evs[0].Type)
	assert.Equal(t, "alias.go", evs[0].File)
}

func TestCursorHooksTemplateMatchesDisk(t *testing.T) {
	require.NotEmpty(t, CursorHooksJSON)
	var cfg map[string]any
	require.NoError(t, json.Unmarshal(CursorHooksJSON, &cfg))
	assert.EqualValues(t, 1, cfg["version"])
	assert.Contains(t, string(CursorHooksJSON), "agentcity hook cursor")
	assert.Contains(t, string(CursorHooksJSON), "preToolUse")
	assert.Contains(t, string(CursorHooksJSON), "afterFileEdit")

	disk, err := os.ReadFile(filepath.Join("..", "..", "plugins", "native-fallbacks", "cursor.hooks.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(CursorHooksJSON), string(disk))
}

func TestCursorLogsNormalized(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	raw, err := os.ReadFile(filepath.Join("testdata", "cursor_pre_edit.json"))
	require.NoError(t, err)
	_, err = CursorAdapter{}.Decode(raw)
	require.NoError(t, err)
	entries := logs.FilterMessage("hook.cursor_normalized").All()
	require.NotEmpty(t, entries)
	got := map[string]string{}
	for _, f := range entries[0].Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, AgentCursor, got["agent"])
	assert.Equal(t, "hook.cursor_normalized", got["event"])
}
