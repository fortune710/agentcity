package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestCLILogsCommandCompleted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	require.NotEmpty(t, logs.FilterMessage("cli.command_started").All())
	require.NotEmpty(t, logs.FilterMessage("cli.command_completed").All())
	entry := logs.FilterMessage("cli.command_completed").All()[0]
	got := map[string]string{}
	for _, f := range entry.Context {
		got[f.Key] = f.String
	}
	assert.Equal(t, "version", got["command"])
}

func TestDoctorInspectsRotatingLog(t *testing.T) {
	logging.ResetDefaultForTest()
	t.Cleanup(logging.ResetDefaultForTest)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	logDir := filepath.Join(home, ".config", "agentcity", "logs")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "agentcity.log"), []byte(`{"level":"error","msg":"previous failure"}`+"\n"), 0o600))

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"doctor"})
	require.NoError(t, cmd.Execute())
	out := stdout.String()
	assert.Contains(t, out, "agentcity.log")
	assert.Contains(t, out, "previous failure")
}

func TestCLIContinuesWhenLogDirUnavailable(t *testing.T) {
	logging.ResetDefaultForTest()
	t.Cleanup(logging.ResetDefaultForTest)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// Leave ~/.config/agentcity writable for consent/config, but block the log dir.
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".config", "agentcity"), 0o750))
	blocker := filepath.Join(home, ".config", "agentcity", "logs")
	require.NoError(t, os.WriteFile(blocker, []byte("not-a-dir"), 0o600))

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stderr.String(), "logging init failed")
	assert.Contains(t, stdout.String(), "agentcity")
}
