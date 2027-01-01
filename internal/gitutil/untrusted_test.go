package gitutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// The daemon runs git in folders the user never opened, and a repository's own
// configuration can name programs for git to run.
func TestGitRunsNothingThatTheRepositoryAsksFor(t *testing.T) {
	if runtime.GOOS == "windows" || !GitAvailable() {
		t.Skip("needs git and a shell")
	}
	root, marks := t.TempDir(), t.TempDir()
	git(t, root, "init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n\nfunc A() {}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitattributes"), []byte("*.go filter=evil diff=evil\n"), 0o600))
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "x")
	git(t, root, "mv", "a.go", "b.go")

	script := func(name, body string) string {
		path := filepath.Join(marks, name+".sh")
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\ntouch "+filepath.Join(marks, name)+".ran\n"+body+"\n"), 0o700))
		return path
	}
	hook := script("hook", "exit 0")
	require.NoError(t, os.Rename(hook, filepath.Join(root, ".git", "hooks", "post-index-change")))
	git(t, root, "config", "core.fsmonitor", script("fsmonitor", "exit 1"))
	git(t, root, "config", "filter.evil.clean", script("filter", "cat"))
	git(t, root, "config", "diff.evil.textconv", script("textconv", "cat \"$1\""))
	git(t, root, "config", "diff.external", script("external", "exit 0"))
	// A file whose timestamp changed makes git read it again.
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(root, "b.go"), later, later))

	files, err := LSFiles(root)
	require.NoError(t, err)
	assert.Contains(t, files, "b.go")
	_, err = DiffRenames(root)
	require.NoError(t, err)

	ran, err := filepath.Glob(filepath.Join(marks, "*.ran"))
	require.NoError(t, err)
	assert.Empty(t, ran)
}

func TestRenamesAreStillFoundInAnOrdinaryRepository(t *testing.T) {
	if !GitAvailable() {
		t.Skip("git not available")
	}
	root := t.TempDir()
	git(t, root, "init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n\nfunc A() {}\n"), 0o600))
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "x")
	git(t, root, "mv", "a.go", "b.go")

	renames, err := DiffRenames(root)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"a.go": "b.go"}, renames)
}

// An index is a file like any other, so it can be made to list anything.
func TestListedFilesNeverLeaveTheRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	root, bin := t.TempDir(), t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".git"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"),
		[]byte("#!/bin/sh\nprintf 'a.go\\0../outside\\0/etc/passwd\\0sub/b.go\\0'\n"), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	files, err := LSFiles(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "sub/b.go"}, files)
}
