package layout

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/metrics"
)

func TestADistrictHoldsItsBuildings(t *testing.T) {
	// A district is sized by how many files it has, but a file keeps its lot
	// when its neighbours go.
	files := make([]FileSpec, 9)
	for i := range files {
		files[i] = FileSpec{
			Path: fmt.Sprintf("core/f%d.go", i), Hash: fmt.Sprint(i), Footprint: metrics.Footprint{W: 1, D: 1},
		}
	}
	first, err := Pack(nil, files, PackOptions{})
	require.NoError(t, err)
	left, err := Pack(first, files[8:], PackOptions{})
	require.NoError(t, err)
	for _, b := range left.Buildings {
		at := left.Districts[0].Bounds
		assert.True(t, b.Pos.X >= at.X && b.Pos.X+float64(b.Footprint.W) <= at.X+at.W &&
			b.Pos.Z >= at.Z && b.Pos.Z+float64(b.Footprint.D) <= at.Z+at.D,
			"%s at %v is outside %v", b.ID, b.Pos, at)
	}
}
