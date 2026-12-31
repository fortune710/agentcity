package city

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sampleGitignore = `# build artifacts
node_modules/
build/
apps/tmp/
/vendor/

# file pattern must not become a city directory ignore
*.log

# negation must not be imported as a city ignore
!keep/

`

func TestInitImportsGitignoreDirectoryPatterns(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(sampleGitignore), 0o644))

	c, err := Init(dir, Options{Name: "import-city"})
	require.NoError(t, err)

	ignorePath := filepath.Join(dir, ".agentcityignore")
	require.FileExists(t, ignorePath)
	ignoreBody, err := os.ReadFile(ignorePath)
	require.NoError(t, err)
	ignoreText := string(ignoreBody)

	assert.Contains(t, ignoreText, "node_modules/")
	assert.Contains(t, ignoreText, "build/")
	assert.Contains(t, ignoreText, "apps/tmp/")
	assert.Contains(t, ignoreText, "/vendor/")
	assert.NotContains(t, ignoreText, "*.log")
	assert.NotContains(t, ignoreText, "!keep/")
	assert.NotContains(t, ignoreText, "# build artifacts")

	assert.Contains(t, c.Overrides.HiddenFolders, "vendor")
	assert.Contains(t, c.Overrides.HiddenFolders, "dist")
	assert.Contains(t, c.Overrides.HiddenFolders, "node_modules")
	assert.Contains(t, c.Overrides.HiddenFolders, ".git")
	assert.Contains(t, c.Overrides.HiddenFolders, "build")
	assert.Contains(t, c.Overrides.HiddenFolders, "tmp")
	assert.NotContains(t, c.Overrides.HiddenFolders, "keep")
	assert.Equal(t, 1, countString(c.Overrides.HiddenFolders, "node_modules"))
	assert.Equal(t, 1, countString(c.Overrides.HiddenFolders, "vendor"))

	raw, err := os.ReadFile(filepath.Join(dir, ".agentcity", "city.json"))
	require.NoError(t, err)
	var persisted City
	require.NoError(t, json.Unmarshal(raw, &persisted))
	assert.Equal(t, c.Overrides.HiddenFolders, persisted.Overrides.HiddenFolders)
}

func TestInitGitignoreImportIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(sampleGitignore), 0o644))

	_, err := Init(dir, Options{Name: "import-city"})
	require.NoError(t, err)

	firstIgnore, err := os.ReadFile(filepath.Join(dir, ".agentcityignore"))
	require.NoError(t, err)

	c, err := Init(dir, Options{Name: "import-city", Force: true})
	require.NoError(t, err)

	secondIgnore, err := os.ReadFile(filepath.Join(dir, ".agentcityignore"))
	require.NoError(t, err)

	assert.Equal(t, 1, strings.Count(string(secondIgnore), "node_modules/"))
	assert.Equal(t, 1, strings.Count(string(secondIgnore), "build/"))
	assert.Equal(t, 1, strings.Count(string(secondIgnore), "apps/tmp/"))
	assert.Equal(t, 1, strings.Count(string(secondIgnore), "/vendor/"))
	assert.Equal(t, string(firstIgnore), string(secondIgnore))
	assert.Equal(t, 1, countString(c.Overrides.HiddenFolders, "build"))
	assert.Equal(t, 1, countString(c.Overrides.HiddenFolders, "tmp"))
}

func TestInitWithoutGitignoreLeavesIgnoreFilesUnchanged(t *testing.T) {
	dir := t.TempDir()

	c, err := Init(dir, Options{Name: "plain-city"})
	require.NoError(t, err)

	_, giErr := os.Stat(filepath.Join(dir, ".gitignore"))
	assert.True(t, os.IsNotExist(giErr), "init must not invent a .gitignore for this feature")
	_, ignoreErr := os.Stat(filepath.Join(dir, ".agentcityignore"))
	assert.True(t, os.IsNotExist(ignoreErr), "init must not create .agentcityignore without a pre-existing .gitignore")
	assert.Equal(t, []string{"vendor", "dist", "node_modules", ".git"}, c.Overrides.HiddenFolders)
}

func TestParseGitignoreDirectoryPatterns(t *testing.T) {
	patterns := parseGitignoreDirectoryPatterns(sampleGitignore + "node_modules\ncoverage/\n.agentcity/reports/\n")
	assert.Equal(t, []string{"node_modules/", "build/", "apps/tmp/", "/vendor/", "node_modules", "coverage/"}, patterns)
}

func TestInitAppendsGitignoreDirsToExistingAgentcityignore(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("build/\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".agentcityignore"), []byte("secret/\n"), 0o644))

	_, err := Init(dir, Options{Name: "append-city"})
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, ".agentcityignore"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "secret/")
	assert.Contains(t, string(data), "build/")
}

func countString(items []string, want string) int {
	n := 0
	for _, item := range items {
		if item == want {
			n++
		}
	}
	return n
}
