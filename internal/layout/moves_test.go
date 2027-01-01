package layout

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

func TestCrossFolderMove(t *testing.T) {
	opts := PackOptions{SpareRatio: 0.3, Root: t.TempDir()}
	base, err := Pack(nil, sampleFiles(), opts)
	require.NoError(t, err)
	var id string
	for _, b := range base.Buildings {
		if b.Path != nil && *b.Path == "internal/a.go" {
			id = b.ID
		}
	}
	files := []FileSpec{
		{Path: "cmd/a.go", Hash: "h1", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
	next, err := Pack(base, files, opts)
	require.NoError(t, err)
	var moved *city.Building
	var empty *city.Building
	for i := range next.Buildings {
		b := &next.Buildings[i]
		if b.ID == id {
			if b.LotStatus == "empty" {
				empty = b
			} else {
				moved = b
			}
		}
	}
	require.NotNil(t, moved)
	require.NotNil(t, empty)
	assert.Equal(t, "cmd/a.go", *moved.Path)
	assert.NotEqual(t, "internal", districtFolder(moved.DistrictID))
	assert.Equal(t, "empty", empty.LotStatus)
}

func TestSameFolderRename(t *testing.T) {
	opts := PackOptions{SpareRatio: 0.3, Root: t.TempDir()}
	base, err := Pack(nil, sampleFiles(), opts)
	require.NoError(t, err)
	var id string
	var pos city.Pos
	for _, b := range base.Buildings {
		if b.Path != nil && *b.Path == "internal/a.go" {
			id, pos = b.ID, b.Pos
		}
	}
	files := []FileSpec{
		{Path: "internal/renamed.go", Hash: "h1", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
	next, err := Pack(base, files, opts)
	require.NoError(t, err)
	for _, b := range next.Buildings {
		if b.ID == id && b.LotStatus == "occupied" {
			assert.Equal(t, pos, b.Pos)
			assert.Equal(t, "internal/renamed.go", *b.Path)
			return
		}
	}
	t.Fatal("renamed building not found")
}

func TestPinnedBuildingMoveStays(t *testing.T) {
	opts := PackOptions{SpareRatio: 0.3, Root: t.TempDir()}
	base, err := Pack(nil, sampleFiles(), opts)
	require.NoError(t, err)
	var id string
	var pos city.Pos
	var dist string
	for _, b := range base.Buildings {
		if b.Path != nil && *b.Path == "internal/a.go" {
			id, pos, dist = b.ID, b.Pos, b.DistrictID
		}
	}
	base.Overrides.PinnedBuildings = []string{id}
	files := []FileSpec{
		{Path: "cmd/a.go", Hash: "h1", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
	next, err := Pack(base, files, opts)
	require.NoError(t, err)
	for _, b := range next.Buildings {
		if b.ID == id && b.LotStatus == "occupied" {
			assert.Equal(t, pos, b.Pos)
			assert.Equal(t, dist, b.DistrictID)
			assert.Equal(t, "cmd/a.go", *b.Path)
			return
		}
	}
	t.Fatal("pinned building missing")
}

func districtFolder(id string) string {
	if len(id) > 4 {
		return id[4:]
	}
	return id
}
