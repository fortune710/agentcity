package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTelemetryDefaultDisabledAndUnprompted(t *testing.T) {
	cfg := Default()
	assert.False(t, cfg.Telemetry.Enabled)
	assert.False(t, cfg.Telemetry.Prompted)
	assert.Equal(t, DefaultPostHogHost, cfg.Telemetry.Host)

	loaded, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.NoError(t, err)
	assert.False(t, loaded.Telemetry.Enabled)
	assert.False(t, loaded.Telemetry.Prompted)
}

func TestShouldPromptSkippedInCIOrNonTTY(t *testing.T) {
	cfg := Default()
	tests := []struct {
		name string
		env  PromptEnv
		want bool
	}{
		{name: "interactive tty", env: PromptEnv{TTY: true}, want: true},
		{name: "ci", env: PromptEnv{TTY: true, CI: true}, want: false},
		{name: "non-tty", env: PromptEnv{TTY: false}, want: false},
		{name: "already prompted", env: PromptEnv{TTY: true, Prompted: true}, want: false},
		{name: "hook command", env: PromptEnv{TTY: true, Command: "hook"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cfg
			c.Telemetry.Prompted = tt.env.Prompted
			assert.Equal(t, tt.want, ShouldPrompt(c, tt.env))
		})
	}
}

func TestResolveEnabledNonInteractiveDefaultOff(t *testing.T) {
	cfg := Default()
	got := ResolveEnabled(cfg, ResolveOpts{TTY: false, CI: true})
	assert.False(t, got)
}

func TestResolveEnabledEnvAndFlagOverride(t *testing.T) {
	cfg := Default()
	assert.True(t, ResolveEnabled(cfg, ResolveOpts{Env: "on", TTY: false, CI: true}))
	assert.False(t, ResolveEnabled(cfg, ResolveOpts{Env: "off", TTY: true}))
	assert.True(t, ResolveEnabled(cfg, ResolveOpts{Flag: "on", TTY: false}))
	assert.False(t, ResolveEnabled(cfg, ResolveOpts{Flag: "off", Env: "on", TTY: true}))

	cfg.Telemetry.Enabled = true
	cfg.Telemetry.Prompted = true
	assert.True(t, ResolveEnabled(cfg, ResolveOpts{TTY: false}))
	assert.False(t, ResolveEnabled(cfg, ResolveOpts{Env: "off", TTY: false}))
}

func TestInstallIDPersistsAcrossRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg, err := Load(path)
	require.NoError(t, err)
	require.NoError(t, EnsureInstallID(&cfg))
	require.NotEmpty(t, cfg.Telemetry.InstallID)
	require.NoError(t, Save(path, cfg))

	again, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, cfg.Telemetry.InstallID, again.Telemetry.InstallID)

	require.NoError(t, EnsureInstallID(&again))
	assert.Equal(t, cfg.Telemetry.InstallID, again.Telemetry.InstallID)
}

func TestSaveRoundTripTelemetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")
	cfg := Default()
	cfg.Telemetry.Enabled = true
	cfg.Telemetry.Prompted = true
	cfg.Telemetry.InstallID = "11111111-1111-4111-8111-111111111111"
	cfg.Telemetry.Host = "https://eu.i.posthog.com"
	require.NoError(t, Save(path, cfg))

	loaded, err := Load(path)
	require.NoError(t, err)
	assert.True(t, loaded.Telemetry.Enabled)
	assert.True(t, loaded.Telemetry.Prompted)
	assert.Equal(t, cfg.Telemetry.InstallID, loaded.Telemetry.InstallID)
	assert.Equal(t, "https://eu.i.posthog.com", loaded.Telemetry.Host)
}

func TestDetectCIAndEnvHelpers(t *testing.T) {
	t.Setenv("CI", "true")
	assert.True(t, DetectCI())
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	assert.False(t, DetectCI())

	t.Setenv("AGENTCITY_TELEMETRY", "on")
	assert.Equal(t, "on", TelemetryEnv())
}

func TestLoadAppliesTelemetryHostDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("port: 4747\ntelemetry:\n  enabled: true\n  prompted: true\n"), 0o600))
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, cfg.Telemetry.Enabled)
	assert.Equal(t, DefaultPostHogHost, cfg.Telemetry.Host)
}

func TestEnsureInstallIDNilConfig(t *testing.T) {
	require.Error(t, EnsureInstallID(nil))
}

func TestResolveEnabledInteractiveUsesSavedFlag(t *testing.T) {
	cfg := Default()
	assert.False(t, ResolveEnabled(cfg, ResolveOpts{TTY: true}))
	cfg.Telemetry.Enabled = true
	assert.True(t, ResolveEnabled(cfg, ResolveOpts{TTY: true}))
}

func TestDetectCIGitHubActions(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "true")
	assert.True(t, DetectCI())
}
