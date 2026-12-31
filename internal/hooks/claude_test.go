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

func TestClaudeContractFixtures(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{ClaudeAdapter{}}})
	cases := []struct {
		file     string
		wantType string
		wantFile string
	}{
		{"claude_pre_edit.json", TypeIntent, "internal/hooks/claude.go"},
		{"claude_pre_write.json", TypeIntent, "cmd/agentcity/hook.go"},
		{"claude_post_edit.json", TypeEdited, "README.md"},
		{"claude_post_bash_test.json", TypeTesting, ""},
		{"claude_stop.json", TypeIdle, ""},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw := mustRewriteCwd(t, filepath.Join("testdata", tc.file), root)
			evs, _, err := n.Normalize(AgentClaude, raw)
			require.NoError(t, err)
			require.Len(t, evs, 1)
			assert.Equal(t, tc.wantType, evs[0].Type)
			assert.Equal(t, AgentClaude, evs[0].Agent)
			if tc.wantFile != "" {
				assert.Equal(t, tc.wantFile, evs[0].File)
				assert.NotEmpty(t, evs[0].BuildingID)
			}
		})
	}
}

func TestClaudeRelativePathAgainstCwd(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{ClaudeAdapter{}}})
	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"session_id":      "rel",
		"cwd":             root,
		"tool_name":       "Edit",
		"tool_input":      map[string]string{"file_path": "rel/path.go"},
	}
	raw, _ := json.Marshal(payload)
	evs, _, err := n.Normalize(AgentClaude, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, "rel/path.go", evs[0].File)
}

func TestClaudeSettingsTemplateIsNativeHTTP(t *testing.T) {
	require.NotEmpty(t, ClaudeSettingsJSON)
	var settings map[string]any
	require.NoError(t, json.Unmarshal(ClaudeSettingsJSON, &settings))
	hooks, ok := settings["hooks"].(map[string]any)
	require.True(t, ok)
	pre, ok := hooks["PreToolUse"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, pre)
	entry := pre[0].(map[string]any)
	inner := entry["hooks"].([]any)[0].(map[string]any)
	assert.Equal(t, "http", inner["type"])
	assert.Contains(t, inner["url"], "/hooks/claude")
	assert.NotContains(t, string(ClaudeSettingsJSON), "agentcity hook")

	disk, err := os.ReadFile(filepath.Join("..", "..", "plugins", "claude-code", "settings.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(ClaudeSettingsJSON), string(disk))
}

func TestMergeClaudeSettingsPreservesUnrelatedKeys(t *testing.T) {
	existing := []byte(`{"permissions":{"allow":["Bash"]}, "hooks":{"PreToolUse":[{"matcher":"Other"}]}}`)
	out, err := MergeClaudeSettings(existing)
	require.NoError(t, err)
	var merged map[string]any
	require.NoError(t, json.Unmarshal(out, &merged))
	assert.Contains(t, merged, "permissions")
	hooks := merged["hooks"].(map[string]any)
	pre := hooks["PreToolUse"].([]any)
	require.GreaterOrEqual(t, len(pre), 2)

	// idempotent
	out2, err := MergeClaudeSettings(out)
	require.NoError(t, err)
	var again map[string]any
	require.NoError(t, json.Unmarshal(out2, &again))
	assert.Len(t, again["hooks"].(map[string]any)["PreToolUse"], len(pre))
}

func TestClaudeLogsNormalized(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })
	raw, err := os.ReadFile(filepath.Join("testdata", "claude_pre_edit.json"))
	require.NoError(t, err)
	_, err = ClaudeAdapter{}.Decode(raw)
	require.NoError(t, err)
	entries := logs.FilterMessage("hook.claude_normalized").All()
	require.NotEmpty(t, entries)
	got := map[string]string{}
	for _, f := range entries[0].Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, AgentClaude, got["agent"])
	assert.Equal(t, "hook.claude_normalized", got["event"])
}

func mustRewriteCwd(t *testing.T, path, root string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))
	if _, ok := payload["cwd"]; ok {
		payload["cwd"] = root
	}
	out, err := json.Marshal(payload)
	require.NoError(t, err)
	return out
}
