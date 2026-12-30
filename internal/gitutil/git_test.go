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

func TestIsRepoGitFileWorktree(t *testing.T) {
	if !GitAvailable() {
		t.Skip("git not available")
	}
	main := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = main
	require.NoError(t, cmd.Run())
	require.NoError(t, os.WriteFile(filepath.Join(main, "a.go"), []byte("package a\n"), 0o600))
	cmd = exec.Command("git", "add", "a.go")
	cmd.Dir = main
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "-c", "commit.gpgsign=false", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "init")
	cmd.Dir = main
	require.NoError(t, cmd.Run())

	wt := filepath.Join(t.TempDir(), "wt")
	cmd = exec.Command("git", "worktree", "add", wt, "HEAD")
	cmd.Dir = main
	require.NoError(t, cmd.Run())

	info, err := os.Stat(filepath.Join(wt, ".git"))
	require.NoError(t, err)
	assert.False(t, info.IsDir(), "worktree .git should be a file")
	assert.True(t, IsRepo(wt))
	files, err := LSFiles(wt)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, files)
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

func TestGitAvailableAndDiffRenames(t *testing.T) {
	assert.True(t, GitAvailable())
	dir := t.TempDir()
	renames, err := DiffRenames(dir)
	require.NoError(t, err)
	assert.Empty(t, renames)

	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())
	require.NoError(t, os.WriteFile(filepath.Join(dir, "old name.go"), []byte("package a\n"), 0o600))
	cmd = exec.Command("git", "add", "old name.go")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "-c", "commit.gpgsign=false", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "init")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	require.NoError(t, os.Rename(filepath.Join(dir, "old name.go"), filepath.Join(dir, "new name.go")))
	cmd = exec.Command("git", "add", "-A")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	renames, err = DiffRenames(dir)
	require.NoError(t, err)
	assert.Equal(t, "new name.go", renames["old name.go"])
}
