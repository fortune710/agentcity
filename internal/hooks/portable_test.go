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

func TestPortableContractFixtures(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{
		Root:     root,
		Adapters: []Adapter{PortableAdapter{}},
	})

	cases := []struct {
		file     string
		wantType string
		wantFile string
		wantMove string
		empty    bool
	}{
		{"portable_pre_edit.json", TypeIntent, "internal/hooks/portable.go", "", false},
		{"portable_pre_write.json", TypeIntent, "cmd/agentcity/hook.go", "", false},
		{"portable_post_delete.json", TypeEdited, "old/file.go", "", false},
		{"portable_pre_move.json", TypeIntent, "a/old.go", "b/new.go", false},
		{"portable_post_bash_test.json", TypeTesting, "", "", false},
		{"portable_stop.json", TypeIdle, "", "", false},
		{"portable_session_start.json", "", "", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", tc.file))
			require.NoError(t, err)
			// rewrite cwd to temp root for path resolution
			var payload map[string]any
			require.NoError(t, json.Unmarshal(raw, &payload))
			if _, ok := payload["cwd"]; ok {
				payload["cwd"] = root
			}
			body, err := json.Marshal(payload)
			require.NoError(t, err)

			evs, moves, err := n.Normalize(AgentPortable, body)
			require.NoError(t, err)
			if tc.empty {
				assert.Empty(t, evs)
				return
			}
			require.Len(t, evs, 1)
			assert.Equal(t, tc.wantType, evs[0].Type)
			assert.Equal(t, AgentPortable, evs[0].Agent)
			if tc.wantFile != "" {
				assert.Equal(t, tc.wantFile, evs[0].File)
				assert.NotEmpty(t, evs[0].BuildingID)
			}
			if tc.wantMove != "" {
				require.Len(t, moves, 1)
				assert.Equal(t, tc.wantMove, moves[0].To)
				assert.Equal(t, tc.wantMove, evs[0].MoveTarget)
			}
		})
	}
}

func TestPortableLogsNormalizedEvent(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	raw, err := os.ReadFile(filepath.Join("testdata", "portable_pre_edit.json"))
	require.NoError(t, err)
	_, err = PortableAdapter{}.Decode(raw)
	require.NoError(t, err)
	entries := logs.FilterMessage("hook.portable_normalized").All()
	require.NotEmpty(t, entries)
	got := map[string]string{}
	for _, f := range entries[0].Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, "hook.portable_normalized", got["event"])
	assert.Equal(t, AgentPortable, got["agent"])
}

func TestAgentPluginHooksJSONSchemaRules(t *testing.T) {
	require.NotEmpty(t, AgentPluginHooksJSON)

	var manifest map[string]any
	require.NoError(t, json.Unmarshal(AgentPluginHooksJSON, &manifest))
	assert.EqualValues(t, 1, manifest["version"])
	assert.Equal(t, "agentcity", manifest["name"])

	hooks, ok := manifest["hooks"].(map[string]any)
	require.True(t, ok)
	for _, key := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop"} {
		_, exists := hooks[key]
		assert.True(t, exists, "missing hook %s", key)
	}

	pre, ok := hooks["PreToolUse"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, pre)
	entry, ok := pre[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "file.modify", entry["matcher"])
	cmd, _ := entry["command"].(string)
	assert.Contains(t, cmd, "agentcity hook")

	// plugins path stays in sync with embed
	disk, err := os.ReadFile(filepath.Join("..", "..", "plugins", "agent-plugin", "hooks.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(AgentPluginHooksJSON), string(disk))
}
