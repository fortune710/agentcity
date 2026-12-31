package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRootHelp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"--help"})

	err := cmd.Execute()
	require.NoError(t, err)
	out := stdout.String()
	assert.Contains(t, out, "agentcity")
	assert.Contains(t, out, "init")
	assert.Contains(t, out, "scan")
	assert.Contains(t, out, "up")
	assert.Contains(t, out, "watch")
	assert.Contains(t, out, "hook")
	assert.Contains(t, out, "test")
	assert.Contains(t, out, "replan")
	assert.Contains(t, out, "doctor")
}

func TestVersionJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"version", "--json"})

	err := cmd.Execute()
	require.NoError(t, err)

	var info VersionInfo
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &info))
	assert.NotEmpty(t, info.Version)
}

func TestUnknownFlag(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"--not-a-real-flag"})

	err := cmd.Execute()
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "unknown flag") || strings.Contains(stderr.String(), "unknown flag"))
}

func TestSubcommandStubsRegistered(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)

	expected := []string{"init", "scan", "up", "watch", "hook", "test", "replan", "doctor", "version"}
	for _, name := range expected {
		found := false
		for _, sub := range cmd.Commands() {
			if sub.Name() == name || containsAlias(sub.Aliases, name) {
				found = true
				break
			}
		}
		assert.True(t, found, "expected subcommand %q to be registered", name)
	}
}

func containsAlias(aliases []string, name string) bool {
	for _, a := range aliases {
		if a == name {
			return true
		}
	}
	return false
}
