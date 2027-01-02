package citysync

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
)

// A value taken from the server can be undone here: removing it is a change.
func TestAPulledValueCanBeRemovedAgain(t *testing.T) {
	h, client := newHub(t)
	mine := t.TempDir()
	put(t, mine, "a.go", "package a\n")
	build(t, mine)
	id := syncIn(t, client, mine).CityID

	theirs := clone(t, mine)
	syncIn(t, client, theirs)
	c, err := citybuild.Load(theirs)
	require.NoError(t, err)
	c.Overrides.Landmarks = map[string]city.LandmarkOverride{"a.go": {Label: "Their tower"}}
	require.NoError(t, citybuild.Write(theirs, c))
	require.Equal(t, Patched, syncIn(t, client, theirs).Action)

	require.Equal(t, Pulled, syncIn(t, client, mine).Action)
	c, err = citybuild.Load(mine)
	require.NoError(t, err)
	require.Contains(t, c.Overrides.Landmarks, "a.go")
	c.Overrides.Landmarks = nil
	require.NoError(t, citybuild.Write(mine, c))

	assert.Equal(t, Patched, syncIn(t, client, mine).Action)
	assert.Empty(t, h.docs[id].Overrides.Landmarks, "the removal is sent")
	c, err = citybuild.Load(mine)
	require.NoError(t, err)
	assert.Empty(t, c.Overrides.Landmarks, "and the landmark does not come back")
}

// city.json is committed, so a checkout can take the city's id back out of it.
func TestAFolderThatLostItsCitysIDKeepsItsCity(t *testing.T) {
	h, client := newHub(t)
	root := t.TempDir()
	put(t, root, "a.go", "package a\n")
	build(t, root)
	id := syncIn(t, client, root).CityID
	forget := func() {
		c, err := citybuild.Load(root)
		require.NoError(t, err)
		c.CityID = ""
		require.NoError(t, citybuild.Write(root, c))
	}

	forget()
	assert.Equal(t, id, syncIn(t, client, root).CityID)
	assert.Len(t, h.docs, 1, "no second city")
	c, err := citybuild.Load(root)
	require.NoError(t, err)
	assert.Equal(t, id, c.CityID, "city.json is told again")

	// A city the server no longer has is not held on to.
	forget()
	delete(h.docs, id)
	assert.Equal(t, Created, syncIn(t, client, root).Action)
	assert.Len(t, h.docs, 1)

	// Another server knows nothing of it.
	other, elsewhere := newHub(t)
	forget()
	assert.Equal(t, Created, syncIn(t, elsewhere, root).Action)
	assert.Len(t, other.docs, 1)
}

// The daemon and `agentcity sync` can both find a city not yet synced.
func TestSyncsAtTheSameTimeMakeOneCity(t *testing.T) {
	h, client := newHub(t)
	root := t.TempDir()
	put(t, root, "a.go", "package a\n")
	build(t, root)
	state := t.TempDir()

	var wg sync.WaitGroup
	ids := make([]string, 4)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := *client // each caller is its own program, with its own client
			res, err := Sync(context.Background(), &c, root, Options{StateDir: state})
			assert.NoError(t, err)
			ids[i] = res.CityID
		}()
	}
	wg.Wait()

	assert.Len(t, h.docs, 1)
	for _, id := range ids {
		assert.Equal(t, ids[0], id)
	}
	// Nothing of the lock is left in the project to be committed.
	entries, err := os.ReadDir(filepath.Join(root, ".agentcity"))
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), "lock")
	}
}

func TestAWaitingSyncStopsWhenToldTo(t *testing.T) {
	_, client := newHub(t)
	root, state := t.TempDir(), t.TempDir()
	unlock, err := lockFolder(context.Background(), state, root)
	require.NoError(t, err)
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*lockWait)
	defer cancel()
	_, err = Sync(ctx, client, root, Options{StateDir: state})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// What a downloaded folder brings with it does not make it one the user shared.
func TestSyncedNeedsThisMachinesOwnRecord(t *testing.T) {
	_, client := newHub(t)
	root, state := t.TempDir(), t.TempDir()
	put(t, root, "a.go", "package a\n")
	build(t, root)
	assert.False(t, Synced(state, root, client.Host))

	_, err := Sync(context.Background(), client, root, Options{StateDir: state, DryRun: true})
	require.NoError(t, err)
	assert.False(t, Synced(state, root, client.Host), "a dry run shares nothing")
	_, err = Sync(context.Background(), client, root, Options{StateDir: state})
	require.NoError(t, err)
	assert.True(t, Synced(state, root, client.Host))
	assert.False(t, Synced(state, root, "https://elsewhere.example"), "shared with one server only")
	assert.False(t, Synced(t.TempDir(), root, client.Host))

	// Another project now at the same path names another city, or none.
	c, err := citybuild.Load(root)
	require.NoError(t, err)
	c.CityID = "cty_" + "ffffffffffffffffffffffff"
	require.NoError(t, citybuild.Write(root, c))
	assert.False(t, Synced(state, root, client.Host))
}
