package pathutil

import (
	"os"
	"path/filepath"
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
