package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadMissingStateReturnsEmpty(t *testing.T) {
	t.Parallel()
	st, err := LoadState(t.TempDir())
	require.NoError(t, err)
	require.NotNil(t, st)
	assert.Equal(t, 1, st.Version)
	assert.Empty(t, st.Buildings)
}

func TestSaveAndLoadStateRoundTrip(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	runAt := time.Date(2026, 12, 30, 5, 44, 10, 0, time.UTC)
	st := NewState()
	st.Buildings["b_7f3a9c"] = BuildingRuntime{Test: TestInfo{
		Status:         StatusPass,
		Previous:       StatusFail,
		Failing:        []string{},
		LastRunAt:      runAt,
		Source:         "vitest",
		StaleSinceEdit: false,
	}}

	require.NoError(t, SaveState(root, st))
	got, err := LoadState(root)
	require.NoError(t, err)
	assert.Equal(t, StatusPass, got.Buildings["b_7f3a9c"].Test.Status)
	assert.Equal(t, StatusFail, got.Buildings["b_7f3a9c"].Test.Previous)
	assert.Equal(t, "vitest", got.Buildings["b_7f3a9c"].Test.Source)
	assert.True(t, got.Buildings["b_7f3a9c"].Test.LastRunAt.Equal(runAt))
}

func TestPartialRunMergeLeavesOtherBuildingsUntouched(t *testing.T) {
	t.Parallel()
	st := NewState()
	oldRun := time.Date(2026, 12, 29, 1, 0, 0, 0, time.UTC)
	st.Buildings["b_keep"] = BuildingRuntime{Test: TestInfo{
		Status: StatusFail, Previous: StatusPass, Failing: []string{"old"},
		LastRunAt: oldRun, Source: "jest", StaleSinceEdit: true,
	}}
	st.Buildings["b_run"] = BuildingRuntime{Test: TestInfo{
		Status: StatusFail, Previous: StatusUnknown, Failing: []string{"boom"},
		LastRunAt: oldRun, Source: "vitest", StaleSinceEdit: true,
	}}

	runAt := time.Date(2026, 12, 30, 5, 44, 10, 0, time.UTC)
	transitions := st.Merge(map[string]BuildingUpdate{
		"b_run": {Status: StatusPass, Failing: nil},
	}, runAt, "vitest")

	require.Len(t, transitions, 1)
	assert.Equal(t, Transition{ID: "b_run", Status: StatusPass, Previous: StatusFail}, transitions[0])

	updated := st.Buildings["b_run"].Test
	assert.Equal(t, StatusPass, updated.Status)
	assert.Equal(t, StatusFail, updated.Previous)
	assert.Empty(t, updated.Failing)
	assert.Equal(t, runAt, updated.LastRunAt)
	assert.Equal(t, "vitest", updated.Source)
	assert.False(t, updated.StaleSinceEdit)

	kept := st.Buildings["b_keep"].Test
	assert.Equal(t, StatusFail, kept.Status)
	assert.Equal(t, StatusPass, kept.Previous)
	assert.Equal(t, []string{"old"}, kept.Failing)
	assert.Equal(t, oldRun, kept.LastRunAt)
	assert.Equal(t, "jest", kept.Source)
	assert.True(t, kept.StaleSinceEdit)
}

func TestMarkStaleWhenEditAfterLastRun(t *testing.T) {
	t.Parallel()
	st := NewState()
	runAt := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	st.Buildings["b_7f3a9c"] = BuildingRuntime{Test: TestInfo{
		Status: StatusPass, LastRunAt: runAt, Source: "vitest",
	}}

	assert.False(t, st.MarkStale("b_7f3a9c", runAt))
	assert.False(t, st.Buildings["b_7f3a9c"].Test.StaleSinceEdit)

	assert.True(t, st.MarkStale("b_7f3a9c", runAt.Add(time.Second)))
	assert.True(t, st.Buildings["b_7f3a9c"].Test.StaleSinceEdit)

	assert.False(t, st.MarkStale("missing", runAt.Add(time.Hour)))
}

func TestStateNeverWritesCityJSON(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cityDir := filepath.Join(root, ".agentcity")
	require.NoError(t, os.MkdirAll(cityDir, 0o755))
	cityPath := filepath.Join(cityDir, "city.json")
	original := []byte(`{"version":1,"name":"demo","buildings":[]}`)
	require.NoError(t, os.WriteFile(cityPath, original, 0o644))

	st := NewState()
	st.Buildings["b_1"] = BuildingRuntime{Test: TestInfo{Status: StatusPass, Source: "vitest"}}
	require.NoError(t, SaveState(root, st))

	got, err := os.ReadFile(cityPath)
	require.NoError(t, err)
	assert.Equal(t, original, got)

	raw, err := os.ReadFile(filepath.Join(cityDir, "state.json"))
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Contains(t, decoded, "buildings")
	assert.NotContains(t, string(got), "staleSinceEdit")
}

func TestDeleteStateRebuildsCleanly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	st := NewState()
	st.Buildings["b_1"] = BuildingRuntime{Test: TestInfo{Status: StatusFail}}
	require.NoError(t, SaveState(root, st))
	require.NoError(t, os.Remove(StatePath(root)))

	got, err := LoadState(root)
	require.NoError(t, err)
	assert.Empty(t, got.Buildings)
}

func TestIngestReportsPartialVitestRun(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCity(t, root, `{
	  "version": 1,
	  "name": "demo",
	  "grid": {"unit": 1, "roadWidth": 2},
	  "districts": [],
	  "buildings": [
	    {"id": "b_packer", "path": "internal/layout/packer.ts", "districtId": "dst_x", "pos": {"x": 0, "z": 0}, "footprint": {"w": 1, "d": 1}, "lotStatus": "occupied"},
	    {"id": "b_other", "path": "src/other.ts", "districtId": "dst_x", "pos": {"x": 2, "z": 0}, "footprint": {"w": 1, "d": 1}, "lotStatus": "occupied"}
	  ]
	}`)

	prev := NewState()
	oldRun := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	prev.Buildings["b_other"] = BuildingRuntime{Test: TestInfo{
		Status: StatusPass, Previous: StatusUnknown, LastRunAt: oldRun, Source: "vitest",
	}}
	require.NoError(t, SaveState(root, prev))

	reportDir := filepath.Join(root, ".agentcity", "reports")
	require.NoError(t, os.MkdirAll(reportDir, 0o755))
	src, err := os.ReadFile(filepath.Join("testdata", "vitest_fail.json"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(reportDir, "vitest.json"), src, 0o644))

	runAt := time.Date(2026, 12, 30, 6, 0, 0, 0, time.UTC)
	st, transitions, err := IngestReports(root, reportDir, runAt, nil)
	require.NoError(t, err)
	require.Len(t, transitions, 1)
	assert.Equal(t, "b_packer", transitions[0].ID)
	assert.Equal(t, StatusFail, transitions[0].Status)

	assert.Equal(t, StatusFail, st.Buildings["b_packer"].Test.Status)
	assert.Equal(t, []string{"packer rejects overlap"}, st.Buildings["b_packer"].Test.Failing)
	assert.Equal(t, StatusPass, st.Buildings["b_other"].Test.Status)
	assert.Equal(t, oldRun, st.Buildings["b_other"].Test.LastRunAt)
}

func writeCity(t *testing.T, root, body string) {
	t.Helper()
	dir := filepath.Join(root, ".agentcity")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "city.json"), []byte(body), 0o644))
}
