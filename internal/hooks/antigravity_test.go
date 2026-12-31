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

func TestAntigravityContractFixtures(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{AntigravityAdapter{}}})
	cases := []struct {
		file     string
		wantType string
		wantFile string
	}{
		{"antigravity_pre_write.json", TypeIntent, "internal/hooks/antigravity.go"},
		{"antigravity_post_replace.json", TypeEdited, "README.md"},
		{"antigravity_stop.json", TypeIdle, ""},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw := mustRewriteCwd(t, filepath.Join("testdata", tc.file), root)
			evs, _, err := n.Normalize(AgentAntigravity, raw)
			require.NoError(t, err)
			require.Len(t, evs, 1)
			assert.Equal(t, tc.wantType, evs[0].Type)
			assert.Equal(t, AgentAntigravity, evs[0].Agent)
			assert.NotEmpty(t, evs[0].SessionID)
			if tc.wantFile != "" {
				assert.Equal(t, tc.wantFile, evs[0].File)
				assert.NotEmpty(t, evs[0].BuildingID)
			}
		})
	}
}

func TestAntigravityPrefersTargetFile(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{AntigravityAdapter{}}})
	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"session_id":      "prefer",
		"cwd":             root,
		"tool_name":       "write_to_file",
		"tool_input": map[string]string{
			"TargetFile": "preferred.go",
			"file_path":  "fallback.go",
		},
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	evs, _, err := n.Normalize(AgentAntigravity, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, "preferred.go", evs[0].File)
}

func TestAntigravityHooksTemplateMatchesDisk(t *testing.T) {
	require.NotEmpty(t, AntigravityHooksJSON)
	assert.Contains(t, string(AntigravityHooksJSON), "agentcity hook antigravity")
	assert.Contains(t, string(AntigravityHooksJSON), "write_file|edit_file|write_to_file|replace_file_content")
	var cfg struct {
		Hooks map[string][]map[string]any `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(AntigravityHooksJSON, &cfg))
	require.Len(t, cfg.Hooks["Stop"], 1)
	assert.Equal(t, "agentcity hook antigravity", cfg.Hooks["Stop"][0]["command"])

	disk, err := os.ReadFile(filepath.Join("..", "..", "plugins", "native-fallbacks", "antigravity.hooks.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(AntigravityHooksJSON), string(disk))
}

func TestAntigravityLogsNormalized(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	raw, err := os.ReadFile(filepath.Join("testdata", "antigravity_pre_write.json"))
	require.NoError(t, err)
	_, err = AntigravityAdapter{}.Decode(raw)
	require.NoError(t, err)
	entries := logs.FilterMessage("hook.antigravity_normalized").All()
	require.NotEmpty(t, entries)
	got := map[string]string{}
	for _, f := range entries[0].Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, AgentAntigravity, got["agent"])
	assert.Equal(t, "hook.antigravity_normalized", got["event"])
}
