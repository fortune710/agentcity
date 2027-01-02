package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

func buildingIDs(t *testing.T, s *supervisor, w *worker) map[string]string {
	t.Helper()
	built, _, err := s.buildCity(w)
	require.NoError(t, err)
	out := map[string]string{}
	for _, b := range built.Buildings {
		if b.Path != nil {
			out[*b.Path] = b.ID
		}
	}
	return out
}

func TestNewFilesKeepTheirBuildingInAFolderThatIsOnlyRead(t *testing.T) {
	root := project(t, t.TempDir(), "found")
	s, w := &supervisor{}, &worker{city: City{Path: root, Source: SourceDiscovery}}
	cart := filepath.Join(root, "cart.go")
	require.NoError(t, os.WriteFile(cart, []byte("package main\n"), 0o600))
	first := buildingIDs(t, s, w)
	require.Len(t, first, 2)
	require.NoError(t, os.WriteFile(cart, []byte("package main\n\nfunc total() {}\n"), 0o600))
	assert.Equal(t, first, buildingIDs(t, s, w))
}

func TestARepeatingFailureIsTriedLessAndLessOften(t *testing.T) {
	root := project(t, t.TempDir(), "broken")
	real := rebuild
	t.Cleanup(func() { rebuild = real })
	var attempts atomic.Int32
	rebuild = func(string, *city.City) (*city.City, []city.Finding, map[string]metrics.FileMetrics, error) {
		attempts.Add(1)
		return nil, nil, nil, errors.New("a folder cannot be read")
	}
	reg := Open(t.TempDir())
	_, err := reg.Register(root, "", SourceInit)
	require.NoError(t, err)
	startDaemonRescanning(t, reg, t.TempDir(), time.Hour)

	time.Sleep(1500 * time.Millisecond) // thirty tries at every poll
	assert.Less(t, attempts.Load(), int32(10))
	assert.Greater(t, attempts.Load(), int32(2), "it must still try again")
}
