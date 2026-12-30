package city

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitNonGitFolder(t *testing.T) {
	dir := t.TempDir()
	c, err := Init(dir, Options{Name: "nongit-city"})
	require.NoError(t, err)
	assert.Equal(t, "nongit-city", c.Name)
	assert.Equal(t, 1, c.Version)
	assert.FileExists(t, filepath.Join(dir, ".agentcity", "city.json"))
	_, err = os.Stat(filepath.Join(dir, ".gitignore"))
	assert.True(t, os.IsNotExist(err), "should not create .gitignore without git")
}

func TestInitGitFolderUpdatesGitignoreIdempotent(t *testing.T) {
	dir := t.TempDir()
	run := exec.Command("git", "init")
	run.Dir = dir
	require.NoError(t, run.Run())

	_, err := Init(dir, Options{Name: "git-city"})
	require.NoError(t, err)

	giPath := filepath.Join(dir, ".gitignore")
	require.FileExists(t, giPath)
	data, err := os.ReadFile(giPath)
	require.NoError(t, err)
	content := string(data)
	assert.Contains(t, content, ".agentcity/state.json")
	assert.Contains(t, content, ".agentcity/cache.db")
	assert.Contains(t, content, ".agentcity/reports/")

	// Second init without --force should refuse
	_, err = Init(dir, Options{Name: "git-city"})
	require.Error(t, err)

	_, err = Init(dir, Options{Name: "git-city", Force: true})
	require.NoError(t, err)

	data2, err := os.ReadFile(giPath)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(data2), ".agentcity/state.json"))
}

func TestInitForceOverwrites(t *testing.T) {
	dir := t.TempDir()
	_, err := Init(dir, Options{Name: "first"})
	require.NoError(t, err)
	c, err := Init(dir, Options{Name: "second", Force: true})
	require.NoError(t, err)
	assert.Equal(t, "second", c.Name)
}
