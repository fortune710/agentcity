package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/tests"
)

func TestTestCmdRequiresCommand(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"test"})
	err := cmd.Execute()
	require.Error(t, err)
}

func TestTestCmdIngestsVitestReport(t *testing.T) {
	root := t.TempDir()
	writeMinimalCity(t, root)

	reportSrc, err := os.ReadFile(filepath.Join("..", "..", "internal", "tests", "testdata", "vitest_fail.json"))
	require.NoError(t, err)

	script := filepath.Join(root, "fake-vitest.sh")
	reportPath := filepath.Join(root, ".agentcity", "reports", "vitest.json")
	scriptBody := "#!/bin/sh\nmkdir -p \"" + filepath.Dir(reportPath) + "\"\ncat > \"" + reportPath + "\" <<'EOF'\n" + string(reportSrc) + "\nEOF\n"
	require.NoError(t, os.WriteFile(script, []byte(scriptBody), 0o755))

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"test", "--path", root, "--", script})
	require.NoError(t, cmd.Execute(), stderr.String())

	st, err := tests.LoadState(root)
	require.NoError(t, err)
	require.Contains(t, st.Buildings, "b_packer")
	assert.Equal(t, tests.StatusFail, st.Buildings["b_packer"].Test.Status)
	assert.Equal(t, "vitest", st.Buildings["b_packer"].Test.Source)

	var payload struct {
		Transitions []tests.Transition `json:"transitions"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &payload))
	require.Len(t, payload.Transitions, 1)
	assert.Equal(t, "b_packer", payload.Transitions[0].ID)
	assert.Equal(t, tests.StatusFail, payload.Transitions[0].Status)
}

func TestTestCmdInjectsVitestReporterFlags(t *testing.T) {
	root := t.TempDir()
	writeMinimalCity(t, root)

	argsFile := filepath.Join(root, "args.txt")
	script := filepath.Join(root, "vitest")
	fixture, err := filepath.Abs(filepath.Join("..", "..", "internal", "tests", "testdata", "vitest_pass.json"))
	require.NoError(t, err)
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + argsFile + "\"\nmkdir -p \"" + filepath.Join(root, ".agentcity", "reports") + "\"\ncp \"" + fixture + "\" \"" + filepath.Join(root, ".agentcity", "reports", "vitest.json") + "\"\n"
	require.NoError(t, os.WriteFile(script, []byte(body), 0o755))

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"test", "--path", root, "--", script, "run"})
	require.NoError(t, cmd.Execute(), stderr.String())

	got, err := os.ReadFile(argsFile)
	require.NoError(t, err)
	assert.Contains(t, string(got), "--reporter=json")
	assert.Contains(t, string(got), "--outputFile=")
}

func TestTestCmdPartialRunPreservesUntouchedBuilding(t *testing.T) {
	root := t.TempDir()
	writeMinimalCity(t, root)

	prev := tests.NewState()
	prev.Buildings["b_other"] = tests.BuildingRuntime{Test: tests.TestInfo{Status: tests.StatusPass, Source: "jest"}}
	require.NoError(t, tests.SaveState(root, prev))

	reportSrc, err := os.ReadFile(filepath.Join("..", "..", "internal", "tests", "testdata", "vitest_pass.json"))
	require.NoError(t, err)
	script := filepath.Join(root, "runner.sh")
	reportPath := filepath.Join(root, ".agentcity", "reports", "vitest.json")
	scriptBody := "#!/bin/sh\nmkdir -p \"" + filepath.Dir(reportPath) + "\"\ncat > \"" + reportPath + "\" <<'EOF'\n" + string(reportSrc) + "\nEOF\n"
	require.NoError(t, os.WriteFile(script, []byte(scriptBody), 0o755))

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"test", "--path", root, "--", script})
	require.NoError(t, cmd.Execute(), stderr.String())

	st, err := tests.LoadState(root)
	require.NoError(t, err)
	assert.Equal(t, tests.StatusPass, st.Buildings["b_other"].Test.Status)
	assert.Equal(t, "jest", st.Buildings["b_other"].Test.Source)
	assert.Equal(t, tests.StatusPass, st.Buildings["b_packer"].Test.Status)
}

func TestTestCmdMissingCityJSON(t *testing.T) {
	root := t.TempDir()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"test", "--path", root, "--", "true"})
	err := cmd.Execute()
	require.Error(t, err)
}

func writeMinimalCity(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, ".agentcity")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	body := `{
	  "version": 1,
	  "name": "demo",
	  "grid": {"unit": 1, "roadWidth": 2},
	  "districts": [],
	  "buildings": [
	    {"id": "b_packer", "path": "internal/layout/packer.ts", "districtId": "dst_x", "pos": {"x": 0, "z": 0}, "footprint": {"w": 1, "d": 1}, "lotStatus": "occupied"},
	    {"id": "b_other", "path": "src/other.ts", "districtId": "dst_x", "pos": {"x": 2, "z": 0}, "footprint": {"w": 1, "d": 1}, "lotStatus": "occupied"}
	  ]
	}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "city.json"), []byte(body), 0o644))
}
