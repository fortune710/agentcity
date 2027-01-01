package citybuild

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

func build(t *testing.T, root string) *city.City {
	t.Helper()
	prev, err := Load(root)
	if err != nil {
		prev = &city.City{Version: 1, Name: "web", Grid: city.Grid{Unit: 1, RoadWidth: 2}}
	}
	c, _, _, err := Rebuild(root, prev)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".agentcity"), 0o750))
	require.NoError(t, Write(root, c))
	return c
}

func put(t *testing.T, root, name, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(body), 0o600))
}

func assertUniqueBuildings(t *testing.T, c *city.City) {
	t.Helper()
	seen := map[string]bool{}
	for _, b := range c.Buildings {
		assert.False(t, seen[b.ID], "building %s appears twice", b.ID)
		seen[b.ID] = true
	}
}

// The daemon lays out many cities in one process, and `init` gives them no
// cityId, so two folders named "web" must not share what the packer remembers.
func TestCitiesWithTheSameNameDoNotShareLayoutMemory(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "x.go", "package a\n\nfunc FromA() {}\n")
	put(t, b, "x.go", "package b\n")
	build(t, b)
	build(t, a)

	put(t, b, "copy.go", "package a\n\nfunc FromA() {}\n")
	assertUniqueBuildings(t, build(t, b))
}

func TestACopiedFileGetsItsOwnBuilding(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.go", "package a\n\nfunc A() {}\n")
	build(t, root)

	put(t, root, "b.go", "package a\n\nfunc A() {}\n")
	c := build(t, root)
	assertUniqueBuildings(t, c)
	assert.Len(t, c.Buildings, 2)
}

// A move is recognised by content, and another city's content must not count.
func TestAMoveIsNotInferredFromAnotherCity(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "y.go", "package a\n\nfunc FromA() {}\n")
	put(t, b, "y.go", "package b\n")
	old := build(t, b).Buildings[0].ID
	build(t, a)

	require.NoError(t, os.Remove(filepath.Join(b, "y.go")))
	put(t, b, "z.go", "package a\n\nfunc FromA() {}\n")
	for _, building := range build(t, b).Buildings {
		if building.Path != nil && *building.Path == "z.go" {
			assert.NotEqual(t, old, building.ID)
		}
	}
}
