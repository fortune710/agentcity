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
		"cmd/main.go":             "package main\n",
		"internal/a.go":           "package internal\n",
		"README.md":               "# hi\n",
		"node_modules/x/index.js": "export {}\n",
		"docs/manual.pdf":         "%PDF-1.4\n",
		"assets/logo.png":         "\x89PNG\r\n",
		"tmp/nul.bin":             "a\x00b",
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
	// No commit: Scan uses `git ls-files` (index). Avoid depending on commit.gpgsign.

	a, err := Scan(nonGit)
	require.NoError(t, err)
	b, err := Scan(gitRoot)
	require.NoError(t, err)

	pathsA := relPaths(a)
	pathsB := relPaths(b)
	assert.Equal(t, pathsA, pathsB)
	assert.Equal(t, []string{".gitignore", "README.md", "cmd/main.go", "internal/a.go"}, pathsA)
	assert.True(t, sort.StringsAreSorted(pathsA))
	for _, f := range a {
		assert.NotEmpty(t, f.Hash)
	}
}

func TestScanIgnoresNestedNodeModules(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "apps/web/node_modules/pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "apps/web/node_modules/pkg/x.js"), []byte("export {}\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "apps/web/src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "apps/web/src/app.js"), []byte("export {}\n"), 0o600))

	files, err := Scan(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"apps/web/src/app.js"}, relPaths(files))
}

func TestScanSkipsRTFDocuments(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "report.rtf"), []byte(`{\rtf1\ansi A document}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	files, err := Scan(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"main.go"}, relPaths(files))
}

func TestScanRejectsNonRegularGitCandidates(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "vendorlib"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "vendorlib", "x.go"), []byte("package vendorlib\n"), 0o600))

	cmd := exec.Command("git", "init")
	cmd.Dir = root
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "add", "main.go")
	cmd.Dir = root
	require.NoError(t, cmd.Run())

	// Simulate a tracked directory path (submodule-like) in the index by writing
	// a fake ls-files style candidate: create a symlink-to-dir and also ensure
	// Scan does not abort when a directory path appears in candidates.
	target := filepath.Join(root, "vendorlib")
	link := filepath.Join(root, "linked")
	require.NoError(t, os.Symlink(target, link))

	files, err := Scan(root)
	require.NoError(t, err)
	paths := relPaths(files)
	assert.Contains(t, paths, "main.go")
	assert.NotContains(t, paths, "linked")
	assert.NotContains(t, paths, "vendorlib")
}

func TestScanKeepsDotfilesOutsideHiddenDirs(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, ".eslintrc.js"), []byte("module.exports = {}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	files, err := Scan(root)
	require.NoError(t, err)
	assert.Equal(t, []string{".eslintrc.js", "main.go"}, relPaths(files))
}

func relPaths(files []File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.RelPath
	}
	return out
}
