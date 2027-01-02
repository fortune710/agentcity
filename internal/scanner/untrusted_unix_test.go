//go:build unix

package scanner

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func scanned(t *testing.T, root string) []string {
	t.Helper()
	type result struct {
		files []File
		err   error
	}
	done := make(chan result, 1)
	go func() {
		files, err := Scan(root)
		done <- result{files, err}
	}()
	select {
	case r := <-done:
		require.NoError(t, r.err)
		var out []string
		for _, f := range r.files {
			out = append(out, f.RelPath)
		}
		return out
	case <-time.After(3 * time.Second):
		t.Fatal("the scan hung")
		return nil
	}
}

func TestAnIgnoreFileThatIsAPipeDoesNotHangTheScan(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	require.NoError(t, syscall.Mkfifo(filepath.Join(root, ".gitignore"), 0o600))
	require.NoError(t, syscall.Mkfifo(filepath.Join(root, ".agentcityignore"), 0o600))
	assert.Equal(t, []string{"main.go"}, scanned(t, root))
}

func TestFilesBehindALinkedFolderAreNotRead(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "notes.txt"), []byte("private\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "sub"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "sub", "notes.txt"), []byte("mine\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		cmd := exec.Command("git", args...) // #nosec G204 -- fixed arguments
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	require.Equal(t, []string{"main.go", "sub/notes.txt"}, scanned(t, root))

	// The index still lists the file, but the folder now leads elsewhere.
	require.NoError(t, os.RemoveAll(filepath.Join(root, "sub")))
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "sub")))
	assert.Equal(t, []string{"main.go"}, scanned(t, root))
}
