package layout

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

func emptyLots(c *city.City) []city.Building {
	var out []city.Building
	for _, b := range c.Buildings {
		if b.LotStatus == "empty" {
			out = append(out, b)
		}
	}
	return out
}

func replan(t *testing.T, c *city.City) *city.City {
	t.Helper()
	out, err := Replan(c, ReplanOptions{Compact: true})
	require.NoError(t, err)
	return out
}

func TestPackKeepsEmptyLotOnLaterRebuilds(t *testing.T) {
	first := repack(t, nil, []FileSpec{spec("a.go", 1), spec("b.go", 1)})
	deleted := byFilePath(first)["b.go"]
	rest := []FileSpec{spec("a.go", 1)}

	c := repack(t, first, rest)
	require.Len(t, emptyLots(c), 1)
	again := repack(t, c, rest)

	require.Len(t, emptyLots(again), 1)
	lot := emptyLots(again)[0]
	assert.Equal(t, deleted.ID, lot.ID)
	assert.Equal(t, deleted.Pos, lot.Pos)
	assert.Equal(t, "b.go", lot.PreviousPath)
	assert.Equal(t, c, again, "an unchanged rebuild changes nothing")
}

func TestPackNeverBuildsOnAnEmptyLot(t *testing.T) {
	first := repack(t, nil, []FileSpec{spec("a.go", 1), spec("b.go", 1)})
	c := repack(t, first, []FileSpec{spec("b.go", 1)})

	c = repack(t, c, []FileSpec{spec("b.go", 1), spec("c.go", 1)})
	c = repack(t, c, []FileSpec{spec("a.go", 1), spec("b.go", 1), spec("c.go", 1)})

	assertSound(t, c)
	require.Len(t, emptyLots(c), 1, "a returning file is a new building")
	assert.NotEqual(t, byFilePath(first)["a.go"].Pos, byFilePath(c)["a.go"].Pos)
}

func TestPackGrowthStopsAtAnEmptyLot(t *testing.T) {
	first := repack(t, nil, []FileSpec{spec("a.go", 1), spec("b.go", 1)})
	c := repack(t, first, []FileSpec{spec("a.go", 1)})

	c = repack(t, c, []FileSpec{spec("a.go", 6)})

	assertSound(t, c)
	assert.Len(t, emptyLots(c), 1)
}

func TestPackReplanFreesTheEmptyLot(t *testing.T) {
	first := repack(t, nil, []FileSpec{spec("a.go", 1), spec("b.go", 1)})
	c := repack(t, first, []FileSpec{spec("b.go", 1)})

	c = repack(t, replan(t, c), []FileSpec{spec("b.go", 1), spec("c.go", 1)})

	assert.Empty(t, emptyLots(c))
	assert.Equal(t, byFilePath(first)["a.go"].Pos, byFilePath(c)["c.go"].Pos)
}

func TestPackKeepsTheDistrictOfAnEmptyLot(t *testing.T) {
	first := repack(t, nil, []FileSpec{spec("main.go", 1), spec("pkg/a.go", 1)})
	c := repack(t, first, []FileSpec{spec("pkg/a.go", 1)})
	require.Len(t, c.Districts, 2)

	c = repack(t, c, []FileSpec{spec("pkg/a.go", 1), spec("zz/new.go", 1)})

	assertSound(t, c)
	assertTidy(t, c)
	assert.Len(t, c.Districts, 3)
	c = repack(t, replan(t, c), []FileSpec{spec("pkg/a.go", 1), spec("zz/new.go", 1)})
	assert.Len(t, c.Districts, 2, "replan lets the district go")
}

func TestPackListsAMovedBuildingBeforeItsOldLot(t *testing.T) {
	original := spec("a/f.go", 1)
	moved := original
	moved.Path = "b/f.go"

	c := repack(t, repack(t, nil, []FileSpec{original}), []FileSpec{moved})

	// The two share an ID, and lookups by ID take the first match.
	require.Len(t, c.Buildings, 2)
	assert.Equal(t, "occupied", c.Buildings[0].LotStatus)
	assert.Equal(t, c.Buildings[0].ID, c.Buildings[1].ID)
	assert.Equal(t, c, repack(t, c, []FileSpec{moved}))
}

func TestPackDropsAnEmptyLotThatWasBuiltOver(t *testing.T) {
	gone := lotAt("b_gone", "gone.go", 1.5, 1.5, 1)
	prev := handBuilt(
		vacate(gone, gone.Footprint),
		lotAt("b_main", "main.go", 1.5, 1.5, 1),
	)

	c := repack(t, prev, []FileSpec{spec("main.go", 1)})

	assertSound(t, c)
	assert.Empty(t, emptyLots(c))
	assert.Equal(t, city.Pos{X: 1.5, Z: 1.5}, byFilePath(c)["main.go"].Pos)
}

// A city.json written before districts were kept for their lots can hold a lot
// whose district is gone.
func TestPackPlacesNewDistrictsPastAnOrphanedLot(t *testing.T) {
	gone := lotAt("b_gone", "old/gone.go", 14, 1.5, 1)
	gone.DistrictID = "dst_old"
	prev := handBuilt(
		vacate(gone, gone.Footprint),
		lotAt("b_main", "main.go", 1.5, 1.5, 1),
	)

	c := repack(t, prev, []FileSpec{spec("main.go", 1), spec("new/n.go", 1)})

	require.Len(t, emptyLots(c), 1)
	for _, d := range c.Districts {
		assert.False(t, overlaps(d.Bounds, area(emptyLots(c)[0])), "district %s covers the lot", d.Path)
	}
}
