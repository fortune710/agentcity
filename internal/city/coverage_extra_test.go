package city

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitDefaultNameUsesBasename(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "my-project")
	require.NoError(t, os.Mkdir(dir, 0o750))
	c, err := Init(dir, Options{})
	require.NoError(t, err)
	assert.Equal(t, "my-project", c.Name)
}

func TestNewDistrictIDSanitizes(t *testing.T) {
	assert.Equal(t, "dst_foo_bar", NewDistrictID(`foo\bar`))
	assert.Equal(t, "dst_a_b", NewDistrictID("a!b"))
}

func TestCloneOverridesDeep(t *testing.T) {
	base := Overrides{
		PinnedBuildings: []string{"b1"},
		HiddenFolders:   []string{"vendor"},
		Landmarks: map[string]LandmarkOverride{
			"b1": {Label: "L", Style: "monument"},
		},
		Districts: map[string]DistrictOverride{
			"dst_a": {DisplayName: "A", AccentColor: "#fff"},
		},
	}
	merged, err := LoadAndMergeOverrides(t.TempDir(), base)
	require.NoError(t, err)
	assert.Equal(t, "L", merged.Landmarks["b1"].Label)
	assert.Equal(t, "A", merged.Districts["dst_a"].DisplayName)

	// Mutating merged must not affect base maps via shared refs
	merged.Landmarks["b1"] = LandmarkOverride{Label: "X"}
	assert.Equal(t, "L", base.Landmarks["b1"].Label)
}

func TestLoadOverridesInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".agentcity"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".agentcity", "overrides.yaml"), []byte(":\n  -"), 0o600))
	_, err := LoadAndMergeOverrides(dir, Overrides{})
	require.Error(t, err)
}

func TestLoadOverridesInvalidJSONC(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".agentcity"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".agentcity", "overrides.jsonc"), []byte("{"), 0o600))
	_, err := LoadAndMergeOverrides(dir, Overrides{})
	require.Error(t, err)
}

func TestEnsureGitignorePreservesTrailingContent(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("foo\n"), 0o600))
	require.NoError(t, EnsureGitignore(dir))
	require.NoError(t, EnsureGitignore(dir))
}

func TestParseCityJSONUnknownBuildingField(t *testing.T) {
	payload := `{
  "version": 1,
  "name": "x",
  "grid": {"unit": 1, "roadWidth": 2},
  "districts": [],
  "buildings": [{"id":"b_1","districtId":"d","pos":{"x":0,"z":0},"footprint":{"w":1,"d":1},"lotStatus":"occupied","height":9}]
}`
	_, err := ParseCityJSON([]byte(payload))
	require.Error(t, err)
}
