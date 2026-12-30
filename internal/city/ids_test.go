package city

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBuildingIDFormat(t *testing.T) {
	id := NewBuildingID("internal/layout/packer.go")
	assert.True(t, strings.HasPrefix(id, "b_"))
	assert.Len(t, id, 8)
}

func TestNewDistrictID(t *testing.T) {
	assert.Equal(t, "dst_internal_layout", NewDistrictID("internal/layout"))
	assert.Equal(t, "dst_root", NewDistrictID("."))
	assert.Equal(t, "dst_root", NewDistrictID(""))
}

func TestValidateEdgeCases(t *testing.T) {
	require.Error(t, Validate(nil))
	require.Error(t, Validate(&City{Version: 2, Name: "x", Grid: Grid{Unit: 1, RoadWidth: 2}}))
	require.Error(t, Validate(&City{Version: 1, Name: "", Grid: Grid{Unit: 1, RoadWidth: 2}}))
	require.Error(t, Validate(&City{Version: 1, Name: "x", Grid: Grid{Unit: 0, RoadWidth: 2}}))
	require.Error(t, Validate(&City{Version: 1, Name: "x", Grid: Grid{Unit: 1, RoadWidth: 0}}))
	require.Error(t, Validate(&City{Version: 1, Name: "x", CityID: "bad", Grid: Grid{Unit: 1, RoadWidth: 2}}))
	require.Error(t, Validate(&City{
		Version: 1, Name: "x", Grid: Grid{Unit: 1, RoadWidth: 2},
		Districts: []District{{ID: "bad", Path: "p", Bounds: Bounds{W: 1, D: 1}}},
	}))
	require.Error(t, Validate(&City{
		Version: 1, Name: "x", Grid: Grid{Unit: 1, RoadWidth: 2},
		Buildings: []Building{{ID: "bad", DistrictID: "d", LotStatus: "occupied", Footprint: Footprint{W: 1, D: 1}}},
	}))
	require.Error(t, Validate(&City{
		Version: 1, Name: "x", Grid: Grid{Unit: 1, RoadWidth: 2},
		Buildings: []Building{{ID: "b_ok", DistrictID: "d", LotStatus: "weird", Footprint: Footprint{W: 1, D: 1}}},
	}))
	require.Error(t, Validate(&City{
		Version: 1, Name: "x", Grid: Grid{Unit: 1, RoadWidth: 2},
		Buildings: []Building{{ID: "b_ok", DistrictID: "d", LotStatus: "occupied", Footprint: Footprint{W: 20, D: 1}}},
	}))
}

func TestLoadOverridesMissingDir(t *testing.T) {
	merged, err := LoadAndMergeOverrides(t.TempDir(), Overrides{PinnedBuildings: []string{"b_a"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"b_a"}, merged.PinnedBuildings)
}
