package citysync

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

// change returns a copy of d with one lot edited.
func change(t *testing.T, d Document, key string, edit func(*Building)) Document {
	t.Helper()
	out, err := Apply(d, nil)
	require.NoError(t, err)
	b := out.Buildings[key]
	edit(&b)
	out.Buildings[key] = b
	return out
}

func noOverlaps(t *testing.T, d Document, keys ...string) {
	t.Helper()
	for _, key := range keys {
		a := d.Buildings[key]
		for other, b := range d.Buildings {
			apart := a.Pos.X+float64(a.Footprint.W) <= b.Pos.X || b.Pos.X+float64(b.Footprint.W) <= a.Pos.X ||
				a.Pos.Z+float64(a.Footprint.D) <= b.Pos.Z || b.Pos.Z+float64(b.Footprint.D) <= a.Pos.Z
			assert.True(t, other == key || apart, "%s at %v overlaps %s at %v", key, a.Pos, other, b.Pos)
		}
	}
}

func TestMergeKeepsTheOnlyChange(t *testing.T) {
	base := aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_2", "core/b.go", 3, 1))
	changed := aDocument(lot("b_1", "core/a.go", 9, 9), lot("b_3", "core/c.go", 12, 1))
	changed.Name, changed.CommitSHA = "renamed", ptr("0123456789012345678901234567890123456789")
	changed.Overrides = city.Overrides{PinnedBuildings: []string{"b_1"}}

	assert.Equal(t, base, Merge(base, base, base))
	assert.Equal(t, changed, Merge(base, changed, base))
	assert.Equal(t, changed, Merge(base, base, changed))
}

func TestMergeGivesNewBuildingsFreeLots(t *testing.T) {
	base := aDocument(lot("b_1", "core/a.go", 1, 1))
	district := base.Districts["dst_core"]
	district.SpareLots = []city.Bounds{{X: 1, Z: 1, W: 2, D: 2}, {X: 4, Z: 1, W: 2, D: 2}, {X: 7, Z: 1, W: 2, D: 2}}
	base.Districts["dst_core"] = district
	// Both sides put a new building on the lot at 4,1.
	local := aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_mine", "core/mine.go", 4, 1))
	remote := aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_theirs", "core/theirs.go", 4, 1))
	local.Districts, remote.Districts = base.Districts, base.Districts

	merged := Merge(base, local, remote)
	require.Len(t, merged.Buildings, 3)
	assert.Equal(t, city.Pos{X: 4, Z: 1}, merged.Buildings["b_theirs"].Pos, "what was shared first stays")
	assert.Equal(t, city.Pos{X: 7, Z: 1}, merged.Buildings["b_mine"].Pos, "the next free spare lot")
	assert.Equal(t, []city.Bounds{{X: 1, Z: 1, W: 2, D: 2}, {X: 4, Z: 1, W: 2, D: 2}},
		merged.Districts["dst_core"].SpareLots, "the claimed lot is no longer spare")
	noOverlaps(t, merged, "b_mine", "b_theirs")
	assert.Equal(t, merged, Merge(base, local, remote), "the same inputs give the same city")
	assert.Len(t, base.Districts["dst_core"].SpareLots, 3, "the inputs are left alone")
	require.NoError(t, merged.Validate())
}

func TestMergeMakesRoomWhenNoSpareLotIsFree(t *testing.T) {
	base := aDocument()
	local := aDocument(lot("b_m1", "core/m1.go", 0, 0), lot("b_m2", "core/m2.go", 0, 0))
	remote := aDocument(lot("b_t", "core/t.go", 0, 0))
	remote = change(t, remote, "b_t", func(b *Building) { b.Footprint = city.Footprint{W: 6, D: 6} })

	merged := Merge(base, local, remote)
	require.Len(t, merged.Buildings, 3)
	noOverlaps(t, merged, "b_m1", "b_m2", "b_t")
	grown := merged.Districts["dst_core"].Bounds
	for _, key := range []string{"b_m1", "b_m2"} {
		assert.LessOrEqual(t, merged.Buildings[key].Pos.Z+1, grown.Z+grown.D, "the district holds "+key)
	}
	far := change(t, remote, "b_t", func(b *Building) { b.Pos = city.Pos{Z: 1e300} })
	assert.Len(t, Merge(base, local, far).Buildings, 3, "odd positions do not hang the merge")
}

func TestManualOverridesWin(t *testing.T) {
	base := aDocument(lot("b_mine", "core/a.go", 1, 1), lot("b_theirs", "core/b.go", 3, 1), lot("b_free", "core/c.go", 5, 1))
	base.Overrides = city.Overrides{HiddenFolders: []string{"dist", "old"}}
	move := func(d Document, z float64) Document {
		for _, key := range []string{"b_mine", "b_theirs", "b_free"} {
			d = change(t, d, key, func(b *Building) { b.Pos.Z = z })
		}
		return d
	}
	local := move(base, 10)
	local.Overrides = city.Overrides{
		PinnedBuildings: []string{"b_mine"}, HiddenFolders: []string{"dist", "old", "tmp"},
		Landmarks: map[string]city.LandmarkOverride{"b_1": {Label: "mine"}},
	}
	remote := move(base, 20)
	remote.Overrides = city.Overrides{
		PinnedBuildings: []string{"b_theirs"}, HiddenFolders: []string{"dist", "vendor"},
		Landmarks: map[string]city.LandmarkOverride{"b_1": {Label: "theirs"}, "b_2": {Label: "also"}},
	}

	merged := Merge(base, local, remote)
	assert.Equal(t, 10.0, merged.Buildings["b_mine"].Pos.Z, "pinned here")
	assert.Equal(t, 20.0, merged.Buildings["b_theirs"].Pos.Z, "pinned there")
	assert.Equal(t, 20.0, merged.Buildings["b_free"].Pos.Z, "nobody pinned it: the shared layout stays")
	assert.Equal(t, []string{"b_mine", "b_theirs"}, merged.Overrides.PinnedBuildings)
	assert.Equal(t, []string{"dist", "tmp", "vendor"}, merged.Overrides.HiddenFolders, "both sides' adds and removals")
	assert.Equal(t, "mine", merged.Overrides.Landmarks["b_1"].Label)
	assert.Equal(t, "also", merged.Overrides.Landmarks["b_2"].Label)
}

func TestMergeCountsAndDeletions(t *testing.T) {
	base := aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_2", "core/b.go", 3, 1), lot("b_3", "core/c.go", 5, 1))
	lines := func(n int) func(*Building) { return func(b *Building) { b.Metrics.LOC = n } }
	local := change(t, base, "b_1", lines(100))
	delete(local.Buildings, "b_2") // gone here, untouched there
	local = change(t, local, "b_3", lines(30))
	remote := change(t, base, "b_1", lines(200))
	delete(remote.Buildings, "b_3") // gone there, changed here

	merged := Merge(base, local, remote)
	assert.Equal(t, 100, merged.Buildings["b_1"].Metrics.LOC, "this machine just measured the file")
	assert.NotContains(t, merged.Buildings, "b_2")
	assert.Equal(t, 30, merged.Buildings["b_3"].Metrics.LOC)

	// Without a common start, as on a second clone, the shared layout stays.
	there := change(t, base, "b_1", func(b *Building) { b.Pos.X, b.Metrics.LOC = 11, 1 })
	first := Merge(Document{}, base, there)
	assert.Equal(t, 11.0, first.Buildings["b_1"].Pos.X)
	assert.Equal(t, 10, first.Buildings["b_1"].Metrics.LOC)
	raw, err := json.Marshal(first)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"b_3"`)
}
