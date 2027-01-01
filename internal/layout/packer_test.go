package layout

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

func sampleFiles() []FileSpec {
	return []FileSpec{
		{Path: "internal/a.go", Hash: "h1", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
}

func TestPackDeterministic(t *testing.T) {
	a, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.25})
	require.NoError(t, err)
	b, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.25})
	require.NoError(t, err)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	assert.Equal(t, ja, jb)
	assertNoOverlaps(t, a)
}

func TestDenseDistrictBoundsHugBuildings(t *testing.T) {
	file := FileSpec{Footprint: metrics.Footprint{W: 2, D: 2}}
	sparse, _ := planDistrict([]FileSpec{file, file}, 0.25, 2)
	assert.Less(t, sparse.W*sparse.D, 24.0*20.0*0.6, "2-building district must be far smaller than legacy 24x20")
	crowdedFiles := make([]FileSpec, 16)
	for i := range crowdedFiles {
		crowdedFiles[i] = file
	}
	crowded, lots := planDistrict(crowdedFiles, 0.25, 1.4)
	assert.Greater(t, crowded.W*crowded.D, sparse.W*sparse.D)
	assert.Len(t, lots, 16+6, "a lot for every file plus the spares")
	cityA, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.2, RoadWidth: 1.4})
	require.NoError(t, err)
	for _, d := range cityA.Districts {
		assert.Less(t, d.Bounds.W, 22.0, d.ID)
		assert.Less(t, d.Bounds.D, 22.0, d.ID)
	}
}

func TestPlaceOnceInvariant(t *testing.T) {
	base, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	pos := map[string]city.Pos{}
	for _, b := range base.Buildings {
		if b.Path != nil {
			pos[*b.Path] = b.Pos
		}
	}
	extra := append(sampleFiles(), FileSpec{Path: "internal/c.go", Hash: "h4", Footprint: metrics.Footprint{W: 2, D: 2}})
	for i := 0; i < 20; i++ {
		extra = append(extra, FileSpec{Path: "internal/n" + string(rune('a'+i)) + ".go", Hash: "hx" + string(rune('a'+i)), Footprint: metrics.Footprint{W: 1, D: 1}})
	}
	next, err := Pack(base, extra, PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	for path, p := range pos {
		found := false
		for _, b := range next.Buildings {
			if b.Path != nil && *b.Path == path {
				assert.Equal(t, p, b.Pos, path)
				found = true
			}
		}
		assert.True(t, found, path)
	}
}

func assertNoOverlaps(t *testing.T, c *city.City) {
	t.Helper()
	type rect struct{ x, z, w, d float64 }
	var occ []rect
	for _, b := range c.Buildings {
		if b.LotStatus != "occupied" {
			continue
		}
		r := rect{b.Pos.X, b.Pos.Z, float64(b.Footprint.W), float64(b.Footprint.D)}
		for _, o := range occ {
			overlap := r.x < o.x+o.w && r.x+r.w > o.x && r.z < o.z+o.d && r.z+r.d > o.z
			assert.False(t, overlap, "buildings overlap")
		}
		occ = append(occ, r)
	}
}
