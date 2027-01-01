package pathutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveFollowsSymlinksForMissingFiles(t *testing.T) {
	real, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	assert.Equal(t, filepath.Join(real, "gone", "file.go"), Resolve(filepath.Join(link, "gone", "file.go")))
}

func TestWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "work", "repo")
	tests := []struct {
		path string
		rel  string
		ok   bool
	}{
		{root, ".", true},
		{filepath.Join(root, "a", "b.go"), "a/b.go", true},
		{filepath.Join(root, "..hidden"), "..hidden", true},
		{filepath.Dir(root), "", false},
		{root + "-other", "", false},
	}
	for _, tc := range tests {
		rel, ok := Within(root, tc.path)
		assert.Equal(t, tc.ok, ok, tc.path)
		assert.Equal(t, tc.rel, rel, tc.path)
	}
}

// On macOS and Windows an agent may report ~/code for a folder named ~/Code.
// The link stands in for a disk that ignores letter case.
func TestWithinIgnoresCaseWhereTheDiskDoes(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "Code", "repo")
	require.NoError(t, os.MkdirAll(root, 0o750))
	if _, err := os.Stat(filepath.Join(base, "code")); err != nil {
		if err := os.Symlink("Code", filepath.Join(base, "code")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	defer func(previous bool) { foldCase = previous }(foldCase)
	foldCase = true

	rel, ok := Within(root, filepath.Join(base, "code", "repo", "a", "b.go"))
	assert.True(t, ok)
	assert.Equal(t, "a/b.go", rel)
	rel, ok = Within(root, filepath.Join(base, "code", "REPO-other", "b.go"))
	assert.False(t, ok, rel)

	foldCase = false
	_, ok = Within(root, filepath.Join(base, "code", "repo", "a.go"))
	assert.Equal(t, runtime.GOOS == "windows", ok, "only Windows ignores case without being told to")
}

func TestReadFileAndWriteFileAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	_, err := ReadFile(path)
	require.ErrorIs(t, err, os.ErrNotExist)

	require.NoError(t, WriteFileAtomic(path, []byte("one"), 0o600))
	require.NoError(t, WriteFileAtomic(path, []byte("two"), 0o600))
	data, err := ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "two", string(data))
	require.Error(t, WriteFileAtomic(filepath.Join(path, "under-a-file"), nil, 0o600))
}
