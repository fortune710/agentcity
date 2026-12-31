package main

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

func TestTelemetryOnOffStatus(t *testing.T) {
	home := isolateCLI(t)
	core, logs := observer.New(zap.InfoLevel)
	logging.SetDefault(zap.New(core))

	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"telemetry", "status"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "off")

	stdout.Reset()
	cmd = NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"telemetry", "on"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "on")

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.True(t, cfg.Telemetry.Enabled)
	assert.True(t, cfg.Telemetry.Prompted)

	updated := logs.FilterMessage("telemetry.consent_updated").All()
	require.NotEmpty(t, updated)
	got := map[string]string{}
	var enabled bool
	for _, f := range updated[len(updated)-1].Context {
		got[f.Key] = f.String
		if f.Key == "enabled" {
			enabled = f.Integer == 1
		}
	}
	assert.Equal(t, "cli_command", got["source"])
	assert.True(t, enabled)
	assert.NotEmpty(t, cfg.Telemetry.InstallID)

	stdout.Reset()
	cmd = NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"telemetry", "off"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "off")

	cfg, err = config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.False(t, cfg.Telemetry.Enabled)

	stdout.Reset()
	cmd = NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"telemetry", "status"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "off")
	assert.Contains(t, stdout.String(), cfg.Telemetry.InstallID)
}

func TestGlobalTelemetryFlagOverrides(t *testing.T) {
	isolateCLI(t)
	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"--telemetry", "on", "telemetry", "status"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "on")

	stdout.Reset()
	cmd = NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"--telemetry=off", "telemetry", "status"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "off")
}

func TestHelpListsTelemetry(t *testing.T) {
	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, io.Discard)
	cmd.SetArgs([]string{"--help"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, stdout.String(), "telemetry")
	assert.Contains(t, stdout.String(), "--telemetry")
}

func TestInvalidTelemetryFlag(t *testing.T) {
	isolateCLI(t)
	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"--telemetry", "maybe", "version"})
	require.Error(t, cmd.Execute())
}
