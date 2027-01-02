package citybuild

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/scanner"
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
	snap := Snapshot(c, map[string]metrics.FileMetrics{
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

func TestWriteReplacesCityJSONWithoutLeftovers(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".agentcity")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))

	built, _, fileMetrics, err := Rebuild(root, nil)
	require.NoError(t, err)
	built.Name = "demo"
	require.NoError(t, Write(root, built))
	require.NoError(t, Write(root, built))

	loaded, err := Load(root)
	require.NoError(t, err)
	assert.Equal(t, "demo", loaded.Name)
	assert.Len(t, Snapshot(loaded, fileMetrics).Buildings, 1)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary files stay behind")
	if runtime.GOOS != "windows" {
		info, err := entries[0].Info()
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	}
}

func TestWriteNeverShowsAPartialFile(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".agentcity"), 0o750))
	c := &city.City{Version: 1, Name: strings.Repeat("x", 1<<20), Grid: city.Grid{Unit: 1, RoadWidth: 2}}
	require.NoError(t, Write(root, c))

	done := make(chan struct{})
	go func() {
		defer close(done)
		other := *c
		other.Name = strings.Repeat("y", 1<<20)
		for i := range 20 {
			assert.NoError(t, Write(root, []*city.City{&other, c}[i%2]))
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
		}
		got, err := Load(root)
		require.NoError(t, err)
		require.Len(t, got.Name, 1<<20)
		time.Sleep(time.Millisecond) // Windows cannot replace a file that stays open
	}
}

func TestLoadAndReconcileReportProblems(t *testing.T) {
	root := t.TempDir()
	_, err := Load(root)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Error(t, Write(filepath.Join(root, "missing"), &city.City{}))

	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	built, _, fileMetrics, err := Rebuild(root, nil)
	require.NoError(t, err)
	files, err := scanner.Scan(root)
	require.NoError(t, err)
	_, err = Reconcile(built, files, fileMetrics)
	require.NoError(t, err)
}
