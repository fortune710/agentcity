package layout

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

func TestReplanDryRunNoWrite(t *testing.T) {
	base, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	files := []FileSpec{
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
	withEmpty, err := Pack(base, files, PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	emptyBefore := countEmptyLots(withEmpty)
	require.Greater(t, emptyBefore, 0)

	out, err := Replan(withEmpty, ReplanOptions{DryRun: true, Compact: true})
	require.NoError(t, err)
	assert.Equal(t, emptyBefore, countEmptyLots(out))
}

func TestReplanCompactsEmptyLots(t *testing.T) {
	base, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	files := []FileSpec{
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
	withEmpty, err := Pack(base, files, PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	out, err := Replan(withEmpty, ReplanOptions{Compact: true})
	require.NoError(t, err)
	assert.Equal(t, 0, countEmptyLots(out))
}

func TestReplanPreservePinned(t *testing.T) {
	base, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	id := base.Buildings[0].ID
	pos := base.Buildings[0].Pos
	base.Overrides.PinnedBuildings = []string{id}
	files := []FileSpec{
		{Path: "internal/b.go", Hash: "h2", Footprint: metrics.Footprint{W: 2, D: 2}},
		{Path: "cmd/main.go", Hash: "h3", Footprint: metrics.Footprint{W: 2, D: 2}},
	}
	withEmpty, err := Pack(base, files, PackOptions{SpareRatio: 0.3})
	require.NoError(t, err)
	out, err := Replan(withEmpty, ReplanOptions{Compact: true, PreservePinned: true})
	require.NoError(t, err)
	for _, b := range out.Buildings {
		if b.ID == id {
			assert.Equal(t, pos, b.Pos)
			return
		}
	}
}

func countEmptyLots(c *city.City) int {
	n := 0
	for _, b := range c.Buildings {
		if b.LotStatus == "empty" {
			n++
		}
	}
	return n
}
