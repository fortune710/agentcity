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

func TestPortableEmitsOneEventPerFileOperation(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{PortableAdapter{}}})
	body, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": "s", "cwd": root,
		"tool_use_id": "t", "tool_name": "apply_patch", "tool_input": map[string]any{},
		"tool_profile": map[string]any{"name": "file.modify", "input": map[string]any{"operations": []map[string]string{
			{"kind": "edit", "path": "a.go"}, {"kind": "write", "path": "b.go"},
		}}},
	})
	require.NoError(t, err)

	evs, _, err := n.Normalize(AgentPortable, body)
	require.NoError(t, err)
	require.Len(t, evs, 2)
	assert.Equal(t, "a.go", evs[0].File)
	assert.Equal(t, "b.go", evs[1].File)
}

func TestPortableIgnoresToolsThatDoNotModifyFiles(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{PortableAdapter{}}})
	cases := map[string]map[string]any{
		"file.read profile": {
			"tool_name": "Read", "tool_input": map[string]string{"file_path": "a.go"},
			"tool_profile": map[string]any{"name": "file.read", "input": map[string]string{"path": "a.go"}},
		},
		"unprofiled read":   {"tool_name": "Read", "tool_input": map[string]string{"file_path": "a.go"}},
		"unprofiled search": {"tool_name": "grep", "tool_input": map[string]string{"path": "a.go"}},
	}
	for name, payload := range cases {
		for _, event := range []string{"PreToolUse", "PostToolUse"} {
			payload["hook_event_name"], payload["session_id"], payload["cwd"] = event, "s", root
			body, err := json.Marshal(payload)
			require.NoError(t, err)
			evs, _, err := n.Normalize(AgentPortable, body)
			require.NoError(t, err)
			assert.Empty(t, evs, "%s %s", event, name)
		}
	}
}

func TestPortableFallsBackToNativeInputWithoutProfile(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{PortableAdapter{}}})
	body, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": "s", "cwd": root,
		"tool_name": "Write", "tool_input": map[string]string{"file_path": "a.go"},
	})
	require.NoError(t, err)

	evs, _, err := n.Normalize(AgentPortable, body)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, TypeIntent, evs[0].Type)
	assert.Equal(t, "a.go", evs[0].File)
}

// The Agent Plugins 1.1.0 schemas are closed: unknown fields invalidate the component.
func TestAgentPluginPackageConformsToSpec(t *testing.T) {
	dir := filepath.Join("..", "..", "plugins", "agent-plugin")

	var manifest map[string]any
	raw, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &manifest))
	assert.Equal(t, "https://agent-plugins.org/schemas/1.1.0/plugin.schema.json", manifest["$schema"])
	assert.Equal(t, "agentcity", manifest["name"])

	var config map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(AgentPluginHooksJSON, &config))
	assert.ElementsMatch(t, []string{"$schema", "hooks"}, keys(config))
	assert.JSONEq(t, `"https://agent-plugins.org/schemas/1.1.0/hooks.schema.json"`, string(config["$schema"]))

	var events map[string][]map[string]any
	require.NoError(t, json.Unmarshal(config["hooks"], &events))
	assert.ElementsMatch(t,
		[]string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop"}, keys(events))
	for event, handlers := range events {
		require.Len(t, handlers, 1, event)
		assert.ElementsMatch(t, []string{"command", "args"}, keys(handlers[0]), event)
		assert.Equal(t, "agentcity", handlers[0]["command"], event)
		assert.Equal(t, []any{"hook", "portable"}, handlers[0]["args"], event)
	}

	disk, err := os.ReadFile(filepath.Join(dir, "hooks.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(AgentPluginHooksJSON), string(disk))
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
