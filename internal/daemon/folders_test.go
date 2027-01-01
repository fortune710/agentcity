package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/protocol"
)

func cityBytes(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(cityFile(root))
	require.NoError(t, err)
	return string(data)
}

func TestSupervisorOnlyReadsFoldersItDiscovered(t *testing.T) {
	home := resolvedTempDir(t)
	found := project(t, filepath.Join(home, "code"), "found")
	before := cityBytes(t, found)
	reg := Open(t.TempDir())
	d := startDaemon(t, reg, home)
	d.serves(t, "found")
	require.NoError(t, os.WriteFile(filepath.Join(found, "cart.go"), []byte("package main\n"), 0o600))
	time.Sleep(time.Second)
	assert.Equal(t, before, cityBytes(t, found))

	// `init` or `up` there makes it the user's city, which is kept on disk.
	_, err := reg.Register(found, "", SourceUp)
	require.NoError(t, err)
	assert.Eventually(t, func() bool { return len(buildingPaths(t, found)) == 2 }, eventually, tick)
}

func TestSupervisorKeepsAnEditMadeWhileItWasBuilding(t *testing.T) {
	root := project(t, t.TempDir(), "before")
	real := rebuild
	t.Cleanup(func() { rebuild = real })
	edited := false
	rebuild = func(path string, prev *city.City) (*city.City, []city.Finding, map[string]metrics.FileMetrics, error) {
		if !edited {
			edited = true
			renamed := *prev
			renamed.Name = "after"
			require.NoError(t, citybuild.Write(path, &renamed))
		}
		return real(path, prev)
	}
	reg := Open(t.TempDir())
	_, err := reg.Register(root, "", SourceInit)
	require.NoError(t, err)

	d := startDaemon(t, reg, t.TempDir())
	d.serves(t, "after")
	c, err := citybuild.Load(root)
	require.NoError(t, err)
	assert.Equal(t, "after", c.Name)
	assert.Equal(t, []string{"main.go"}, buildingPaths(t, root))
}

func TestSupervisorFollowsAFolderThatIsRecreated(t *testing.T) {
	work := t.TempDir()
	root := project(t, work, "again")
	reg := Open(t.TempDir())
	_, err := reg.Register(root, "", SourceInit)
	require.NoError(t, err)
	d := startDaemon(t, reg, t.TempDir())
	d.serves(t, "again")
	require.Eventually(t, func() bool { return len(buildingPaths(t, root)) == 1 }, eventually, tick)

	require.NoError(t, os.RemoveAll(root))
	require.Equal(t, root, project(t, work, "again"))
	// Longer than the removal takes to settle, so that only a live watcher sees
	// the next file.
	time.Sleep(maxSettle + time.Second)
	require.NoError(t, os.WriteFile(filepath.Join(root, "cart.go"), []byte("package main\n"), 0o600))

	assert.Eventually(t, func() bool { return len(buildingPaths(t, root)) == 2 }, eventually, tick)
}

// A clone takes a while, and the next rescan can be minutes away.
func TestSupervisorFindsAFolderThatComesBackLater(t *testing.T) {
	work := t.TempDir()
	root := project(t, work, "later")
	reg := Open(t.TempDir())
	_, err := reg.Register(root, "", SourceInit)
	require.NoError(t, err)
	d := startDaemonRescanning(t, reg, t.TempDir(), time.Hour)
	d.serves(t, "later")
	require.Eventually(t, func() bool { return len(buildingPaths(t, root)) == 1 }, eventually, tick)

	require.NoError(t, os.RemoveAll(root))
	time.Sleep(maxSettle + time.Second)
	// city.json arrives last, in a folder that the watcher does not look into.
	require.NoError(t, os.MkdirAll(root, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	time.Sleep(500 * time.Millisecond)
	newCityDir(t, work, "later", "")

	assert.Eventually(t, func() bool {
		c, err := citybuild.Load(root)
		return err == nil && len(c.Buildings) == 1
	}, eventually, tick)
	warnings := d.logs.FilterMessage("daemon.watch_error").Len()
	assert.Less(t, warnings, 5, "a missing folder is reported once, not at every try")
}

func TestABurstOfEditsSendsOnlyTheSnapshot(t *testing.T) {
	var buildings []protocol.SnapshotBuilding
	var changed []string
	for i := range maxBuildingUpdates + 1 {
		path := fmt.Sprintf("f%d.go", i)
		buildings = append(buildings, protocol.SnapshotBuilding{ID: "b_" + path, Path: path, Loc: i})
		changed = append(changed, path)
	}
	few := buildingUpdates(buildings, changed[:2])
	require.Len(t, few, 2)
	assert.Equal(t, protocol.BuildingUpdated{BuildingID: "b_f1.go", NewLoc: 1}, few[1])
	assert.Empty(t, buildingUpdates(buildings, changed))
}

func TestStatusChecksDoNotGetInTheWay(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, lockName)
	first, err := lockShared(lock)
	require.NoError(t, err)
	// Another check at the same moment must not read as a running daemon.
	_, running, err := Running(dir)
	require.NoError(t, err)
	assert.False(t, running)

	// A daemon that starts during a check waits for it to finish.
	time.AfterFunc(100*time.Millisecond, first)
	startDaemon(t, Open(dir), t.TempDir())
}
