package city

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/scanner"
)

func assertNoSharedGround(t *testing.T, c *City) {
	t.Helper()
	for i, a := range c.Buildings {
		for _, b := range c.Buildings[i+1:] {
			apart := a.Pos.X+float64(a.Footprint.W) <= b.Pos.X || b.Pos.X+float64(b.Footprint.W) <= a.Pos.X ||
				a.Pos.Z+float64(a.Footprint.D) <= b.Pos.Z || b.Pos.Z+float64(b.Footprint.D) <= a.Pos.Z
			assert.True(t, apart, "%s %v and %s %v share ground", a.ID, a.Pos, b.ID, b.Pos)
		}
	}
}

func restore(t *testing.T, c *City, paths ...string) *City {
	t.Helper()
	root := t.TempDir()
	scanned := make([]scanner.File, 0, len(paths))
	mets := map[string]metrics.FileMetrics{}
	for _, p := range paths {
		scanned = append(scanned, scannedFile(root, p, "h:"+p))
		mets[p] = metric(1, "h:"+p, 2)
	}
	res, err := Reconcile(c, scanned, mets)
	require.NoError(t, err)
	return res.City
}

func TestReconcileRestoreSkipsOccupiedSpareLot(t *testing.T) {
	c := baseCity()
	c.Districts[0].SpareLots = []Bounds{{X: 4, Z: 4, W: 4, D: 4}, {X: 18, Z: 12, W: 4, D: 4}}

	got := restore(t, c, "src/keep.go", "src/added.go")

	assertNoSharedGround(t, got)
	assert.Equal(t, Pos{X: 18, Z: 12}, got.Buildings[1].Pos)
	assert.Empty(t, got.Districts[0].SpareLots, "the occupied lot is withdrawn too")
}

func TestReconcileRestoreNeverStacksWithoutSpareLots(t *testing.T) {
	c := baseCity()
	c.Districts[0].SpareLots = nil

	got := restore(t, c, "src/keep.go", "src/a.go", "src/b.go", "src/c.go")

	require.Len(t, got.Buildings, 4)
	assertNoSharedGround(t, got)
}

func TestReconcileRestoreNewDistrictAvoidsExistingBuildings(t *testing.T) {
	c := baseCity()
	c.Buildings[0].Pos = Pos{X: 0, Z: 0}

	got := restore(t, c, "src/keep.go", "pkg/new.go")

	require.Len(t, got.Buildings, 2)
	assertNoSharedGround(t, got)
}
