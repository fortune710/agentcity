package scanner

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTree(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"cmd/main.go":           "package main\n",
		"internal/a.go":         "package internal\n",
		"README.md":             "# hi\n",
		"node_modules/x/index.js": "export {}\n",
		"docs/manual.pdf":       "%PDF-1.4\n",
		"assets/logo.png":       "\x89PNG\r\n",
		"tmp/nul.bin":           "a\x00b",
	}
	for rel, body := range files {
		path := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte("tmp/\n"), 0o600))
}

func TestScanNonGitAndGitProduceSamePaths(t *testing.T) {
	nonGit := t.TempDir()
	writeTree(t, nonGit)

	gitRoot := t.TempDir()
	writeTree(t, gitRoot)
	cmd := exec.Command("git", "init")
	cmd.Dir = gitRoot
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "add", "-A")
	cmd.Dir = gitRoot
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "init")
	cmd.Dir = gitRoot
	require.NoError(t, cmd.Run())

	a, err := Scan(nonGit)
	require.NoError(t, err)
	b, err := Scan(gitRoot)
	require.NoError(t, err)

	pathsA := relPaths(a)
	pathsB := relPaths(b)
	assert.Equal(t, pathsA, pathsB)
	assert.Equal(t, []string{"README.md", "cmd/main.go", "internal/a.go"}, pathsA)
	assert.True(t, sort.StringsAreSorted(pathsA))
	for _, f := range a {
		assert.NotEmpty(t, f.Hash)
	}
}

func relPaths(files []File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.RelPath
	}
	return out
}
