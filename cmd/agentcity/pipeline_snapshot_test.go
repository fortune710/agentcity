package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

func TestSnapshotFromCityIncludesLayout(t *testing.T) {
	path := "main.go"
	c := &city.City{
		CityID: "cty_demo",
		Name:   "demo",
		Grid:   city.Grid{Unit: 1, RoadWidth: 2},
		Districts: []city.District{{
			ID:     "dst_core",
			Path:   "core",
			Bounds: city.Bounds{X: 0, Z: 0, W: 16, D: 12},
			SpareLots: []city.Bounds{{
				X: 12, Z: 8, W: 2, D: 2,
			}},
		}},
		Buildings: []city.Building{{
			ID:         "b_main",
			Path:       &path,
			DistrictID: "dst_core",
			Pos:        city.Pos{X: 2, Z: 3},
			Footprint:  city.Footprint{W: 2, D: 2},
			LotStatus:  "occupied",
		}},
	}
	snap := snapshotFromCity(c, map[string]metrics.FileMetrics{
		path: {Language: "go", Tier: "house", LOC: 40},
	})
	require.NotNil(t, snap.Grid)
	assert.Equal(t, "cty_demo", snap.CityID)
	assert.Equal(t, 1.0, snap.Grid.Unit)
	require.Len(t, snap.Districts, 1)
	assert.Equal(t, "dst_core", snap.Districts[0].ID)
	require.Len(t, snap.Buildings, 1)
	require.NotNil(t, snap.Buildings[0].Pos)
	require.NotNil(t, snap.Buildings[0].Footprint)
	assert.Equal(t, 2.0, snap.Buildings[0].Pos.X)
	assert.Equal(t, 3.0, snap.Buildings[0].Pos.Z)
	assert.Equal(t, 2, snap.Buildings[0].Footprint.W)
	assert.Equal(t, "go", snap.Buildings[0].Language)
}
