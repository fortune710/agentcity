package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func foundPaths(found []Found) []string {
	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, f.Path)
	}
	return out
}

func resolvedTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return dir
}

func TestDiscoverFindsNestedCitiesAndSkipsPersonalFolders(t *testing.T) {
	home := resolvedTempDir(t)
	nested := newCityDir(t, filepath.Join(home, "code", "org"), "api", "cty_api")
	top := newCityDir(t, filepath.Join(home, "projects"), "web", "")
	for _, personal := range []string{"Downloads", "Pictures", "Movies", "Music", "Desktop", "Library", "Documents", "AppData"} {
		newCityDir(t, filepath.Join(home, personal), "private", "")
	}
	newCityDir(t, filepath.Join(home, "code", "node_modules"), "dep", "")
	newCityDir(t, filepath.Join(home, "code", ".cache"), "cached", "")

	found, err := Discover(context.Background(), DiscoveryOptions{Home: home, Roots: []string{home}})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{nested, top}, foundPaths(found))
	for _, f := range found {
		if f.Path == nested {
			assert.Equal(t, "cty_api", f.CityID)
		}
	}
}

func TestDiscoverHonoursExplicitRootInsidePersonalFolder(t *testing.T) {
	home := resolvedTempDir(t)
	city := newCityDir(t, filepath.Join(home, "Documents", "work"), "repo", "")

	found, err := Discover(context.Background(), DiscoveryOptions{Home: home, Roots: []string{filepath.Join(home, "Documents")}})
	require.NoError(t, err)
	assert.Equal(t, []string{city}, foundPaths(found))
}

func TestDiscoverDefaultRootsAndMissingRoots(t *testing.T) {
	home := resolvedTempDir(t)
	var want []string
	for _, root := range []string{"code", "projects", "dev", "src", "workspace"} {
		want = append(want, newCityDir(t, filepath.Join(home, root), "c-"+root, ""))
	}
	newCityDir(t, filepath.Join(home, "elsewhere"), "ignored", "")

	found, err := Discover(context.Background(), DiscoveryOptions{Home: home})
	require.NoError(t, err)
	assert.ElementsMatch(t, want, foundPaths(found))
}

func TestDiscoverStopsAtMaxDepth(t *testing.T) {
	home := resolvedTempDir(t)
	root := filepath.Join(home, "code")
	shallow := newCityDir(t, filepath.Join(root, "a"), "b", "")
	newCityDir(t, filepath.Join(root, "x", "y", "z"), "deep", "")

	found, err := Discover(context.Background(), DiscoveryOptions{Home: home, Roots: []string{root}, MaxDepth: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{shallow}, foundPaths(found))
}

func TestDiscoverPausesBetweenBatchesAndStopsWhenCancelled(t *testing.T) {
	home := resolvedTempDir(t)
	root := filepath.Join(home, "code")
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, name), 0o750))
	}
	var pauses []time.Duration
	opts := DiscoveryOptions{
		Home: home, Roots: []string{root}, DirsPerPause: 2, Pause: 7 * time.Millisecond,
		Sleep: func(_ context.Context, d time.Duration) error { pauses = append(pauses, d); return nil },
	}
	_, err := Discover(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, []time.Duration{7 * time.Millisecond, 7 * time.Millisecond, 7 * time.Millisecond}, pauses)

	ctx, cancel := context.WithCancel(context.Background())
	opts.Sleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	_, err = Discover(ctx, opts)
	require.ErrorIs(t, err, context.Canceled)
}

func TestDiscoverLogsSummary(t *testing.T) {
	home := resolvedTempDir(t)
	newCityDir(t, filepath.Join(home, "code"), "api", "")
	core, logs := observer.New(zap.InfoLevel)
	ctx := logging.IntoContext(context.Background(), zap.New(core))

	_, err := Discover(ctx, DiscoveryOptions{Home: home})
	require.NoError(t, err)
	entries := logs.FilterMessage("daemon.discovery_completed").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	assert.Equal(t, "daemon.discovery_completed", fields["event"])
	assert.EqualValues(t, 1, fields["cities_count"])
	assert.Contains(t, fields, "duration_ms")
}

func TestDiscoverWithoutHomeUsesTheUsersHome(t *testing.T) {
	home := resolvedTempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	city := newCityDir(t, filepath.Join(home, "code"), "api", "")
	newCityDir(t, filepath.Join(home, "Documents"), "private", "")

	found, err := Discover(context.Background(), DiscoveryOptions{})
	require.NoError(t, err)
	assert.Equal(t, []string{city}, foundPaths(found))
	found, err = Discover(context.Background(), DiscoveryOptions{Roots: []string{home}})
	require.NoError(t, err)
	assert.Equal(t, []string{city}, foundPaths(found), "personal folders are still skipped")
}

func TestDiscoverReportsCitiesItCannotRead(t *testing.T) {
	home := resolvedTempDir(t)
	broken := filepath.Join(home, "code", "broken")
	require.NoError(t, os.MkdirAll(filepath.Join(broken, ".agentcity"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(broken, ".agentcity", "city.json"), []byte("<<<<<<< HEAD"), 0o600))
	huge := filepath.Join(home, "code", "huge")
	require.NoError(t, os.MkdirAll(filepath.Join(huge, ".agentcity"), 0o750))
	f, err := os.Create(filepath.Join(huge, ".agentcity", "city.json"))
	require.NoError(t, err)
	require.NoError(t, f.Truncate(maxCityFileBytes+1))
	require.NoError(t, f.Close())
	core, logs := observer.New(zap.InfoLevel)

	found, err := Discover(logging.IntoContext(context.Background(), zap.New(core)), DiscoveryOptions{Home: home})
	require.NoError(t, err)
	assert.Empty(t, found)
	skipped := logs.FilterMessage("daemon.city_skipped").All()
	require.Len(t, skipped, 2)
	assert.Equal(t, broken, skipped[0].ContextMap()["path"])
	assert.Contains(t, skipped[1].ContextMap()["error"], "too large")
}
