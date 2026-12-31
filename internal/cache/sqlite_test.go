package cache

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/tests"
)

func TestShouldUseSQLiteThreshold(t *testing.T) {
	t.Parallel()
	assert.False(t, ShouldUse(DefaultThreshold))
	assert.True(t, ShouldUse(DefaultThreshold+1))
	assert.False(t, ShouldUse(0))
}

func TestSQLiteStateRoundTrip(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "cache.db")
	store, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	runAt := time.Date(2026, 12, 30, 5, 44, 10, 0, time.UTC)
	st := tests.NewState()
	st.Buildings["b_7f3a9c"] = tests.BuildingRuntime{Test: tests.TestInfo{
		Status: tests.StatusPass, Previous: tests.StatusFail, Failing: []string{},
		LastRunAt: runAt, Source: "vitest", StaleSinceEdit: false,
	}}
	st.Buildings["b_other"] = tests.BuildingRuntime{Test: tests.TestInfo{
		Status: tests.StatusFail, Previous: tests.StatusPass, Failing: []string{"boom"},
		LastRunAt: runAt, Source: "junit", StaleSinceEdit: true,
	}}

	require.NoError(t, store.SaveState(st))
	got, err := store.LoadState()
	require.NoError(t, err)
	require.Len(t, got.Buildings, 2)
	assert.Equal(t, tests.StatusPass, got.Buildings["b_7f3a9c"].Test.Status)
	assert.Equal(t, tests.StatusFail, got.Buildings["b_7f3a9c"].Test.Previous)
	assert.Equal(t, []string{"boom"}, got.Buildings["b_other"].Test.Failing)
	assert.True(t, got.Buildings["b_other"].Test.StaleSinceEdit)
	assert.True(t, got.Buildings["b_7f3a9c"].Test.LastRunAt.Equal(runAt))
}

func TestSQLitePartialUpdateLeavesOtherRows(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "cache.db")
	store, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	runAt := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	st := tests.NewState()
	st.Buildings["b_keep"] = tests.BuildingRuntime{Test: tests.TestInfo{Status: tests.StatusPass, LastRunAt: runAt, Source: "jest"}}
	st.Buildings["b_run"] = tests.BuildingRuntime{Test: tests.TestInfo{Status: tests.StatusFail, LastRunAt: runAt, Source: "vitest"}}
	require.NoError(t, store.SaveState(st))

	st.Buildings["b_run"] = tests.BuildingRuntime{Test: tests.TestInfo{Status: tests.StatusPass, Previous: tests.StatusFail, LastRunAt: runAt.Add(time.Minute), Source: "vitest"}}
	require.NoError(t, store.SaveBuilding("b_run", st.Buildings["b_run"]))

	got, err := store.LoadState()
	require.NoError(t, err)
	assert.Equal(t, tests.StatusPass, got.Buildings["b_keep"].Test.Status)
	assert.Equal(t, "jest", got.Buildings["b_keep"].Test.Source)
	assert.Equal(t, tests.StatusPass, got.Buildings["b_run"].Test.Status)
	assert.Equal(t, tests.StatusFail, got.Buildings["b_run"].Test.Previous)
}

func TestOpenCreatesParentDir(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), ".agentcity", "cache.db")
	store, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, store.Close())
}
