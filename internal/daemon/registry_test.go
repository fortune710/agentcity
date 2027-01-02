package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newCityDir(t *testing.T, parent, name, cityID string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".agentcity"), 0o750))
	body := `{"version":1,"name":"` + name + `","grid":{"unit":1,"roadWidth":2},"districts":[],"buildings":[]`
	if cityID != "" {
		body += `,"cityId":"` + cityID + `"`
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".agentcity", "city.json"), []byte(body+"}"), 0o600))
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return resolved
}

func paths(cities []City) []string {
	out := make([]string, 0, len(cities))
	for _, c := range cities {
		out = append(out, c.Path)
	}
	return out
}

func TestRegisterPersistsAndIsIdempotent(t *testing.T) {
	home := t.TempDir()
	city := newCityDir(t, t.TempDir(), "alpha", "")
	reg := Open(home)

	added, err := reg.Register(city, "", SourceInit)
	require.NoError(t, err)
	assert.True(t, added)
	added, err = reg.Register(city+string(os.PathSeparator), "cty_abc", SourceUp)
	require.NoError(t, err)
	assert.False(t, added, "the same folder must not be listed twice")

	got, err := Open(home).List()
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, city, got[0].Path)
	assert.Equal(t, "cty_abc", got[0].CityID)
	assert.Equal(t, SourceInit, got[0].Source, "a later up must not downgrade how the city was added")
	assert.False(t, got[0].AddedAt.IsZero())

	raw, err := os.ReadFile(filepath.Join(home, "registry.json"))
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	assert.EqualValues(t, 1, doc["version"])
}

func TestConcurrentRegisterFromSeparateHandlesKeepsEveryCity(t *testing.T) {
	home := t.TempDir()
	parent := t.TempDir()
	var cities []string
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		cities = append(cities, newCityDir(t, parent, name, ""))
	}
	var wg sync.WaitGroup
	for _, c := range cities {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := Open(home).Register(c, "", SourceInit)
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	got, err := Open(home).List()
	require.NoError(t, err)
	assert.ElementsMatch(t, cities, paths(got))
}

func TestUntrackBlocksDiscoveryUntilExplicitRegister(t *testing.T) {
	tests := []struct {
		name string
		key  func(path string) string
	}{
		{name: "by path", key: func(p string) string { return p }},
		{name: "by city id", key: func(string) string { return "cty_keep" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reg := Open(t.TempDir())
			city := newCityDir(t, t.TempDir(), "alpha", "cty_keep")
			_, err := reg.Register(city, "cty_keep", SourceInit)
			require.NoError(t, err)

			removed, err := reg.Untrack(tc.key(city))
			require.NoError(t, err)
			assert.Equal(t, []string{city}, paths(removed))

			added, err := reg.Register(city, "cty_keep", SourceDiscovery)
			require.NoError(t, err)
			assert.False(t, added, "discovery must not bring an untracked city back")

			added, err = reg.Register(city, "cty_keep", SourceInit)
			require.NoError(t, err)
			assert.True(t, added, "init is an explicit request to track again")
		})
	}
}

func TestUntrackUnknownPathStillBlocksDiscovery(t *testing.T) {
	reg := Open(t.TempDir())
	city := newCityDir(t, t.TempDir(), "alpha", "")

	removed, err := reg.Untrack(city)
	require.NoError(t, err)
	assert.Empty(t, removed)
	added, err := reg.Register(city, "", SourceDiscovery)
	require.NoError(t, err)
	assert.False(t, added)
}

func TestUntrackUnknownCityIDFails(t *testing.T) {
	_, err := Open(t.TempDir()).Untrack("cty_missing")
	require.Error(t, err)
}

func TestPruneMissingForgetsOnlyWhatDiscoveryCanFindAgain(t *testing.T) {
	reg := Open(t.TempDir())
	parent := t.TempDir()
	found := newCityDir(t, parent, "found", "")
	added := newCityDir(t, parent, "added", "")
	kept := newCityDir(t, parent, "kept", "")
	_, err := reg.Register(found, "", SourceDiscovery)
	require.NoError(t, err)
	_, err = reg.Register(added, "", SourceInit)
	require.NoError(t, err)
	_, err = reg.Register(kept, "", SourceDiscovery)
	require.NoError(t, err)
	// A branch switch or an unmounted drive can hide city.json for a while.
	require.NoError(t, os.RemoveAll(found))
	require.NoError(t, os.RemoveAll(added))

	removed, err := reg.PruneMissing()
	require.NoError(t, err)
	assert.Equal(t, []string{found}, paths(removed))
	got, err := reg.List()
	require.NoError(t, err)
	assert.Equal(t, []string{added, kept}, paths(got), "what the user added stays")
}

func foldingCase(t *testing.T) {
	t.Helper()
	was := foldCase
	foldCase = true
	t.Cleanup(func() { foldCase = was })
}

func TestAnotherSpellingOfAnUntrackedFolderStaysUntracked(t *testing.T) {
	foldingCase(t) // macOS and Windows treat Code and code as one folder
	reg := Open(t.TempDir())
	parent := t.TempDir()
	city := newCityDir(t, parent, "Alpha", "")
	_, err := reg.Register(city, "", SourceInit)
	require.NoError(t, err)
	_, err = reg.Untrack(city)
	require.NoError(t, err)

	other := filepath.Join(filepath.Dir(city), "alpha")
	if _, err := os.Stat(other); err != nil {
		require.NoError(t, os.RemoveAll(city)) // a case-sensitive disk
	}
	added, err := reg.Register(other, "", SourceDiscovery)
	require.NoError(t, err)
	assert.False(t, added)
}

func TestFoldersDifferingOnlyInCaseAreKeptApart(t *testing.T) {
	foldingCase(t)
	parent := t.TempDir()
	upper := newCityDir(t, parent, "Alpha", "")
	if _, err := os.Stat(filepath.Join(parent, "alpha")); err == nil {
		t.Skip("case-insensitive filesystem")
	}
	lower := newCityDir(t, parent, "alpha", "")
	reg := Open(t.TempDir())
	for _, c := range []string{upper, lower} {
		added, err := reg.Register(c, "", SourceInit)
		require.NoError(t, err)
		assert.True(t, added)
	}
}

func TestNewerRegistryIsNeverRewritten(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "registry.json")
	newer := `{"version":2,"cities":[],"somethingNew":true}`
	require.NoError(t, os.WriteFile(path, []byte(newer), 0o600))

	_, err := Open(home).Register(newCityDir(t, t.TempDir(), "alpha", ""), "", SourceInit)
	require.Error(t, err)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, newer, string(raw))
}

func TestUntrackAFolderNamedLikeACityID(t *testing.T) {
	reg := Open(t.TempDir())
	parent := t.TempDir()
	city := newCityDir(t, parent, "cty_demo", "")
	_, err := reg.Register(city, "", SourceInit)
	require.NoError(t, err)
	cwd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(parent))
	t.Cleanup(func() { require.NoError(t, os.Chdir(cwd)) })

	removed, err := reg.Untrack("cty_demo")
	require.NoError(t, err)
	assert.Equal(t, []string{city}, paths(removed))
}

func TestCorruptRegistryIsNeverOverwritten(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "registry.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))
	reg := Open(home)

	_, err := reg.List()
	require.Error(t, err)
	_, err = reg.Register(newCityDir(t, t.TempDir(), "alpha", ""), "", SourceInit)
	require.Error(t, err)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{not json", string(raw))
}

func TestWatchSignalsChangesFromAnotherHandle(t *testing.T) {
	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes, err := Open(home).Watch(ctx, 20*time.Millisecond)
	require.NoError(t, err)

	_, err = Open(home).Register(newCityDir(t, t.TempDir(), "alpha", ""), "", SourceInit)
	require.NoError(t, err)
	select {
	case <-changes:
	case <-time.After(5 * time.Second):
		t.Fatal("no change signal after register")
	}

	cancel()
	require.Eventually(t, func() bool {
		select {
		case _, open := <-changes:
			return !open
		default:
			return false
		}
	}, 5*time.Second, 10*time.Millisecond, "channel closes when the context ends")
}

func TestDefaultDir(t *testing.T) {
	// The daemon and the CLI run in different folders, so the path is absolute.
	t.Setenv("AGENTCITY_HOME", filepath.Join("custom", "dir"))
	dir, err := DefaultDir()
	require.NoError(t, err)
	want, err := filepath.Abs(filepath.Join("custom", "dir"))
	require.NoError(t, err)
	assert.Equal(t, want, dir)

	home := t.TempDir()
	t.Setenv("AGENTCITY_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir, err = DefaultDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".agentcity"), dir)
}

func TestLockFileIsExclusiveUntilReleased(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.lock")
	unlock, err := lockFile(path, false)
	require.NoError(t, err)

	_, err = lockFile(path, false)
	require.ErrorIs(t, err, ErrLocked)

	unlock()
	again, err := lockFile(path, false)
	require.NoError(t, err)
	again()
}

func TestUntrackWorksAfterTheFolderIsDeleted(t *testing.T) {
	reg := Open(t.TempDir())
	city := newCityDir(t, t.TempDir(), "alpha", "")
	_, err := reg.Register(city, "", SourceInit)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(city))

	removed, err := reg.Untrack(city)
	require.NoError(t, err)
	assert.Equal(t, []string{city}, paths(removed))
}

func TestChangesFailWhenTheDirIsUnusable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	reg := Open(file)

	_, err := reg.Register(t.TempDir(), "", SourceInit)
	require.Error(t, err)
	_, err = reg.Watch(context.Background(), time.Second)
	require.Error(t, err)
}

func TestUntrackDeletedFolderReachedThroughASymlink(t *testing.T) {
	reg := Open(t.TempDir())
	parent := t.TempDir()
	city := newCityDir(t, parent, "alpha", "")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(parent, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := reg.Register(filepath.Join(link, "alpha"), "", SourceInit)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(city))

	removed, err := reg.Untrack(filepath.Join(link, "alpha"))
	require.NoError(t, err)
	assert.Equal(t, []string{city}, paths(removed))
}
