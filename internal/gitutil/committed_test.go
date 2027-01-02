package gitutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func run(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func committedIn(t *testing.T, root, commit string, maxBytes int64, paths ...string) map[string]string {
	t.Helper()
	want := map[string]bool{}
	for _, p := range paths {
		want[p] = true
	}
	got := map[string]string{}
	require.NoError(t, ReadCommitted(root, commit, want, maxBytes, func(path string, content []byte) {
		got[path] = string(content)
	}))
	return got
}

func TestReadWhatIsCommitted(t *testing.T) {
	root := t.TempDir()
	run(t, root, "init", "-q")
	head, err := Head(root)
	require.NoError(t, err)
	assert.Empty(t, head, "nothing committed yet")
	assert.Empty(t, RemoteURL(root))

	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}
	write("a file.go", "one\n")
	write("big.go", strings.Repeat("x", 100))
	write("same.go", "one\n")
	write("empty.go", "")
	if runtime.GOOS != "windows" {
		require.NoError(t, os.Symlink("a file.go", filepath.Join(root, "link.go")))
	}
	run(t, root, "add", "-A")
	run(t, root, "commit", "-qm", "first")
	run(t, root, "remote", "add", "origin", "git@github.com:org/repo.git")
	write("a file.go", "changed\n")

	head, err = Head(root)
	require.NoError(t, err)
	assert.Len(t, head, 40)
	assert.Equal(t, "git@github.com:org/repo.git", RemoteURL(root))
	assert.Equal(t, map[string]string{"a file.go": "one\n", "same.go": "one\n", "empty.go": ""},
		committedIn(t, root, head, 50, "a file.go", "same.go", "empty.go", "big.go", "link.go", "none.go"))
	assert.Empty(t, committedIn(t, root, head, 50))

	require.Error(t, ReadCommitted(root, strings.Repeat("0", 40), nil, 1, func(string, []byte) {}))
	_, err = Head(t.TempDir())
	require.Error(t, err)
}
