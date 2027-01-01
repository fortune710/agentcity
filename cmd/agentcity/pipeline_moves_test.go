package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

// A long-running command reloads city.json before every rebuild, so a moved
// file keeps its building only if the rebuild names the project to layout.
func TestRebuildCityKeepsBuildingAcrossMove(t *testing.T) {
	root := t.TempDir()
	_, err := city.Init(root, city.Options{})
	require.NoError(t, err)
	src := filepath.Join(root, "old", "a.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(src), 0o750))
	require.NoError(t, os.WriteFile(src, []byte("package a\n\nfunc A() {}\n"), 0o600))

	rebuild := func() *city.City {
		prev, err := loadCity(root)
		require.NoError(t, err)
		built, _, _, err := rebuildCity(root, prev)
		require.NoError(t, err)
		require.NoError(t, writeCity(root, built))
		return built
	}
	idAt := func(c *city.City, path string) string {
		for _, b := range c.Buildings {
			if b.Path != nil && *b.Path == path {
				return b.ID
			}
		}
		require.FailNow(t, "no building", path)
		return ""
	}

	before := idAt(rebuild(), "old/a.go")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "new"), 0o750))
	require.NoError(t, os.Rename(src, filepath.Join(root, "new", "a.go")))

	assert.Equal(t, before, idAt(rebuild(), "new/a.go"))
}
