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

func TestCodexContractFixtures(t *testing.T) {
	root := t.TempDir()
	n := NewNormalizer(Options{Root: root, Adapters: []Adapter{CodexAdapter{}}})
	cases := []struct {
		file     string
		wantType string
		wantFile string
		wantMove string
	}{
		{"codex_pre_patch.json", TypeIntent, "internal/hooks/codex.go", ""},
		{"codex_pre_write.json", TypeIntent, "cmd/agentcity/hook.go", ""},
		{"codex_post_move.json", TypeEdited, "a/old.go", "b/new.go"},
		{"codex_post_bash_test.json", TypeTesting, "", ""},
		{"codex_stop.json", TypeIdle, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw := mustRewriteCwd(t, filepath.Join("testdata", tc.file), root)
			evs, moves, err := n.Normalize(AgentCodex, raw)
			require.NoError(t, err)
			require.Len(t, evs, 1)
			assert.Equal(t, tc.wantType, evs[0].Type)
			assert.Equal(t, AgentCodex, evs[0].Agent)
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

func TestParseApplyPatchMultiFile(t *testing.T) {
	patch := "*** Begin Patch\n" +
		"*** Add File: new/a.go\n" +
		"+package a\n" +
		"*** Update File: old/b.go\n" +
		"@@\n" +
		"-x\n" +
		"+y\n" +
		"*** Delete File: gone/c.go\n" +
		"*** Update File: move/from.go\n" +
		"*** Move to: move/to.go\n" +
		"*** End Patch\n"
	files := ParseApplyPatch(patch)
	require.Len(t, files, 4)
	assert.Equal(t, "new/a.go", files[0].Path)
	assert.Equal(t, "old/b.go", files[1].Path)
	assert.Equal(t, "gone/c.go", files[2].Path)
	assert.Equal(t, "move/from.go", files[3].Path)
	assert.Equal(t, "move/to.go", files[3].MoveTo)
}

func TestCodexHooksTemplateMatchesDisk(t *testing.T) {
	require.NotEmpty(t, CodexHooksJSON)
	var hooks map[string]any
	require.NoError(t, json.Unmarshal(CodexHooksJSON, &hooks))
	assert.Contains(t, string(CodexHooksJSON), "agentcity hook codex")
	assert.Contains(t, string(CodexHooksJSON), `"async": true`)

	disk, err := os.ReadFile(filepath.Join("..", "..", "plugins", "native-fallbacks", "codex.hooks.json"))
	require.NoError(t, err)
	assert.JSONEq(t, string(CodexHooksJSON), string(disk))
}

func TestCodexLogsPatchParsed(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	raw, err := os.ReadFile(filepath.Join("testdata", "codex_pre_patch.json"))
	require.NoError(t, err)
	_, err = CodexAdapter{}.Decode(raw)
	require.NoError(t, err)
	entries := logs.FilterMessage("hook.codex_patch_parsed").All()
	require.NotEmpty(t, entries)
	got := map[string]string{}
	for _, f := range entries[0].Context {
		if f.Type == zapcore.StringType {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, AgentCodex, got["agent"])
	assert.Equal(t, "hook.codex_patch_parsed", got["event"])
}
