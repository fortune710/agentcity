package city

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOverridesYAMLWinsOverDefaults(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".agentcity"), 0o755))
	path := filepath.Join(dir, ".agentcity", "overrides.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
pinnedBuildings:
  - b_keep
districts:
  dst_src:
    displayName: Zoning Office
    accentColor: "#38bdf8"
hiddenFolders:
  - vendor
`), 0o600))

	base := Overrides{
		PinnedBuildings: []string{"b_old"},
		HiddenFolders:   []string{"node_modules"},
	}
	merged, err := LoadAndMergeOverrides(dir, base)
	require.NoError(t, err)
	assert.Equal(t, []string{"b_keep"}, merged.PinnedBuildings)
	assert.Equal(t, "Zoning Office", merged.Districts["dst_src"].DisplayName)
	assert.Equal(t, "#38bdf8", merged.Districts["dst_src"].AccentColor)
	assert.Equal(t, []string{"vendor"}, merged.HiddenFolders)
}

func TestOverridesJSONCWins(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".agentcity"), 0o755))
	path := filepath.Join(dir, ".agentcity", "overrides.jsonc")
	require.NoError(t, os.WriteFile(path, []byte(`{
  // comment allowed in jsonc
  "landmarks": {
    "b_7f3a9c": { "label": "Layout Core", "style": "monument" }
  }
}`), 0o600))

	merged, err := LoadAndMergeOverrides(dir, Overrides{})
	require.NoError(t, err)
	require.Contains(t, merged.Landmarks, "b_7f3a9c")
	assert.Equal(t, "Layout Core", merged.Landmarks["b_7f3a9c"].Label)
}
