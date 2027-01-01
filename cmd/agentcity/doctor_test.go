package main

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/hooks"
)

func TestDoctorHealthyEnvironment(t *testing.T) {
	root := t.TempDir()
	_, err := city.Init(root, city.Options{Name: "Healthy"})
	require.NoError(t, err)

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"doctor", root})
	require.NoError(t, cmd.Execute())
	out := stdout.String()
	assert.Contains(t, out, "ok")
	assert.Contains(t, out, "config")
}

func TestDoctorBusyPortWarning(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"doctor", "--port", strconv.Itoa(port), "--verbose"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "port")
	assert.Contains(t, stdout.String(), "busy")
}

func TestDoctorMissingGitIsInfo(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // hide git binary
	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"doctor", "--verbose"})
	require.NoError(t, cmd.Execute())
	out := stdout.String()
	assert.Contains(t, out, "git")
	assert.NotContains(t, out, "ERROR")
}

func TestDoctorAntiInflationFindings(t *testing.T) {
	root := t.TempDir()
	_, err := city.Init(root, city.Options{Name: "Inflated"})
	require.NoError(t, err)
	// plant a fake building path in city.json
	cityPath := filepath.Join(root, ".agentcity", "city.json")
	raw, err := os.ReadFile(cityPath) //nolint:gosec
	require.NoError(t, err)
	c, err := city.ParseCityJSON(raw)
	require.NoError(t, err)
	fake := "does/not/exist.go"
	c.Buildings = append(c.Buildings, city.Building{
		ID: "b_faked", DistrictID: "dst_root", LotStatus: "occupied",
		Path: &fake, Footprint: city.Footprint{W: 1, D: 1},
	})
	payload, err := json.MarshalIndent(c, "", "  ")
	require.NoError(t, err)
	payload = append(payload, '\n')
	require.NoError(t, os.WriteFile(cityPath, payload, 0o644))

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"doctor", root, "--verbose"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "FAKE_BUILDING")
}

func TestDoctorReportsHookWiring(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", "")
	for _, dir := range []string{".codex", ".cursor"} {
		require.NoError(t, os.Mkdir(filepath.Join(home, dir), 0o750))
	}
	root := t.TempDir()
	_, err := city.Init(root, city.Options{Name: "Wired"})
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o750))

	run := func() string {
		stdout := &bytes.Buffer{}
		cmd := NewRootCmd(stdout, &bytes.Buffer{})
		cmd.SetArgs([]string{"doctor", root})
		require.NoError(t, cmd.Execute())
		return stdout.String()
	}

	before := run()
	assert.Contains(t, before, "warn\thooks\tcursor: missing from .cursor/hooks.json (run agentcity init --hooks)")

	_, err = hooks.InstallProjectHooks(root)
	require.NoError(t, err)

	after := run()
	assert.Contains(t, after, "ok\thooks\tcursor: wired in .cursor/hooks.json")
	assert.Contains(t, after, "ok\thooks\tcodex: wired in .codex/hooks.json")
	assert.Contains(t, after, "warn\thooks\tcodex: trust project hooks with /hooks in Codex")
}

func TestDoctorReportsUnreadableHookConfig(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	_, err := city.Init(root, city.Options{Name: "Broken"})
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".cursor", "hooks.json"), []byte("nope"), 0o600))

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, &bytes.Buffer{})
	cmd.SetArgs([]string{"doctor", root})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "warn\thooks\t")
	assert.Contains(t, stdout.String(), ".cursor/hooks.json")
}
