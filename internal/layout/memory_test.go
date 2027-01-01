package layout

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

// Run with -race: callers pack different cities, and the same one, at once.
func TestPackConcurrentCalls(t *testing.T) {
	roots := []string{t.TempDir(), t.TempDir(), t.TempDir()}
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(root string) {
			defer wg.Done()
			opts := PackOptions{Root: root}
			base, err := Pack(nil, sampleFiles(), opts)
			if !assert.NoError(t, err) {
				return
			}
			_, err = Pack(base, sampleFiles(), opts)
			assert.NoError(t, err)
		}(roots[i%len(roots)])
	}
	wg.Wait()
}

func TestPackDoesNotShareMemoryBetweenProjects(t *testing.T) {
	for _, tc := range []struct{ name, cityID string }{
		{name: "same name, no cityId"},
		// city.json is committed, so two checkouts of a repository share both.
		{name: "same name and cityId", cityID: "cty_shared"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := PackOptions{Root: t.TempDir()}
			second := PackOptions{Root: t.TempDir()}
			prev := &city.City{Name: "api", CityID: tc.cityID}

			// Both start from the same files, so their building IDs match.
			base, err := Pack(prev, sampleFiles(), first)
			require.NoError(t, err)
			otherBase, err := Pack(prev, sampleFiles(), second)
			require.NoError(t, err)
			edited := sampleFiles()
			edited[0].Hash = "edited"
			_, err = Pack(otherBase, edited, second)
			require.NoError(t, err)

			next, err := Pack(base, movedSampleFiles(), first)
			require.NoError(t, err)
			assert.Equal(t, occupiedID(t, base, "internal/a.go"), occupiedID(t, next, "cmd/a.go"))
		})
	}
}

func TestPackWithoutRootRemembersNothing(t *testing.T) {
	base, err := Pack(nil, sampleFiles(), PackOptions{})
	require.NoError(t, err)
	next, err := Pack(base, movedSampleFiles(), PackOptions{})
	require.NoError(t, err)
	assert.NotEqual(t, occupiedID(t, base, "internal/a.go"), occupiedID(t, next, "cmd/a.go"))
}

// movedSampleFiles is sampleFiles with internal/a.go moved to cmd/a.go.
func movedSampleFiles() []FileSpec {
	files := sampleFiles()
	files[0] = FileSpec{Path: "cmd/a.go", Hash: "h1", Footprint: metrics.Footprint{W: 2, D: 2}}
	return files
}

func occupiedID(t *testing.T, c *city.City, path string) string {
	t.Helper()
	for _, b := range c.Buildings {
		if b.Path != nil && *b.Path == path {
			return b.ID
		}
	}
	require.FailNow(t, "no building", path)
	return ""
}
