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
