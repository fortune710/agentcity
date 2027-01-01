package layout

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

// largeProject mimics a real repository: 124 folders, a few of them big, and
// footprints anywhere from 1x1 to 6x6.
func largeProject() []FileSpec {
	var files []FileSpec
	for dir := 0; dir < 124; dir++ {
		count := 5
		if dir%20 == 0 {
			count = 45
		}
		for i := 0; i < count; i++ {
			side := 1 + (dir+i)%6
			p := fmt.Sprintf("pkg/mod%03d/f%02d.go", dir, i)
			files = append(files, FileSpec{Path: p, Hash: p, Footprint: metrics.Footprint{W: side, D: side}})
		}
	}
	return files
}

func TestPackLargeProjectIsRoughlySquare(t *testing.T) {
	c, err := Pack(nil, largeProject(), PackOptions{})
	require.NoError(t, err)

	maxX, maxZ := 0.0, 0.0
	for _, b := range c.Buildings {
		maxX = math.Max(maxX, b.Pos.X+float64(b.Footprint.W))
		maxZ = math.Max(maxZ, b.Pos.Z+float64(b.Footprint.D))
	}
	assert.Less(t, math.Max(maxX, maxZ)/math.Min(maxX, maxZ), 1.5, "city is %.0f x %.0f", maxX, maxZ)
	assert.Zero(t, overlappingBuildings(c), "overlapping building pairs")
	assert.Zero(t, buildingsOutsideDistrict(c), "buildings outside their district")
}

// longRowCity is a city.json as earlier releases wrote it: districts in one row,
// no spare lots left.
func longRowCity(name string) (*city.City, []FileSpec) {
	c := &city.City{Version: 1, Name: name, Grid: city.Grid{Unit: 1, RoadWidth: 2}}
	var files []FileSpec
	for i, dir := range []string{"api", "web"} {
		x := float64(i) * 13
		distID := city.NewDistrictID(dir)
		c.Districts = append(c.Districts, city.District{
			ID: distID, Path: dir, Bounds: city.Bounds{X: x, Z: 0, W: 10, D: 7},
		})
		for j, file := range []string{"a.go", "b.go"} {
			p := dir + "/" + file
			c.Buildings = append(c.Buildings, city.Building{
				ID: city.NewBuildingID(p), Path: &p, DistrictID: distID, LotStatus: "occupied",
				Pos:       city.Pos{X: x + 1.5 + float64(j)*2.6, Z: 1.5},
				Footprint: city.Footprint{W: 2, D: 2},
			})
			files = append(files, FileSpec{Path: p, Hash: p, Footprint: metrics.Footprint{W: 2, D: 2}})
		}
	}
	return c, files
}

func TestPackKeepsExistingCityLayout(t *testing.T) {
	prev, files := longRowCity("keeps-layout")
	// A new file in an existing folder, and a new folder that sorts first.
	for _, p := range []string{"api/c.go", "aaa/new.go"} {
		files = append(files, FileSpec{Path: p, Hash: p, Footprint: metrics.Footprint{W: 4, D: 4}})
	}

	next, err := Pack(prev, files, PackOptions{})
	require.NoError(t, err)

	positions := map[string]city.Pos{}
	for _, b := range next.Buildings {
		positions[*b.Path] = b.Pos
	}
	for _, b := range prev.Buildings {
		assert.Equal(t, b.Pos, positions[*b.Path], *b.Path)
	}
	bounds := map[string]city.Bounds{}
	for _, d := range next.Districts {
		bounds[d.Path] = d.Bounds
	}
	for _, d := range prev.Districts {
		assert.Equal(t, d.Bounds.X, bounds[d.Path].X, d.Path)
		assert.Equal(t, d.Bounds.Z, bounds[d.Path].Z, d.Path)
	}
	assert.Equal(t, prev.Districts[1].Bounds, bounds["web"], "untouched district")
	assert.Zero(t, overlappingBuildings(next), "new files must not land on existing buildings")

	again, err := Pack(next, files, PackOptions{})
	require.NoError(t, err)
	assert.Equal(t, next.Districts, again.Districts)
	assert.Equal(t, next.Buildings, again.Buildings)
}

func overlappingBuildings(c *city.City) int {
	n := 0
	for i, a := range c.Buildings {
		for _, b := range c.Buildings[i+1:] {
			if a.Pos.X < b.Pos.X+float64(b.Footprint.W) && b.Pos.X < a.Pos.X+float64(a.Footprint.W) &&
				a.Pos.Z < b.Pos.Z+float64(b.Footprint.D) && b.Pos.Z < a.Pos.Z+float64(a.Footprint.D) {
				n++
			}
		}
	}
	return n
}

func buildingsOutsideDistrict(c *city.City) int {
	bounds := map[string]city.Bounds{}
	for _, d := range c.Districts {
		bounds[d.ID] = d.Bounds
	}
	n := 0
	for _, b := range c.Buildings {
		d := bounds[b.DistrictID]
		if b.Pos.X < d.X || b.Pos.Z < d.Z ||
			b.Pos.X+float64(b.Footprint.W) > d.X+d.W || b.Pos.Z+float64(b.Footprint.D) > d.Z+d.D {
			n++
		}
	}
	return n
}
