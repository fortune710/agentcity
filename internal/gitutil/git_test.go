package gitutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsRepo(t *testing.T) {
	dir := t.TempDir()
	assert.False(t, IsRepo(dir))
	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())
	assert.True(t, IsRepo(dir))
}

func TestLSFiles(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o600))
	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "add", "a.go")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())
	files, err := LSFiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, files)
}

func TestLSFilesNonRepo(t *testing.T) {
	_, err := LSFiles(t.TempDir())
	require.Error(t, err)
}
