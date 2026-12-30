package city

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureGitignoreNoopWithoutGit(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, EnsureGitignore(dir))
	_, err := os.Stat(filepath.Join(dir, ".gitignore"))
	assert.True(t, os.IsNotExist(err))
}

func TestEnsureGitignoreAppendsWithoutDuplicates(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("node_modules/\n"), 0o644))
	require.NoError(t, EnsureGitignore(dir))
	require.NoError(t, EnsureGitignore(dir))
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(data), ".agentcity/state.json"))
	assert.Contains(t, string(data), "node_modules/")
}
