package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

// ingestServer is a loopback stand-in for PostHog that reports whether logs arrived.
func ingestServer(t *testing.T) (string, func() bool) {
	t.Helper()
	hit := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case hit <- struct{}{}:
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() bool { return len(hit) > 0 }
}

// saveHost opts in to telemetry with host as the config.yaml ingest host.
func saveHost(t *testing.T, host string) string {
	t.Helper()
	path, err := config.DefaultPath()
	require.NoError(t, err)
	cfg := config.Default()
	cfg.Telemetry.Enabled, cfg.Telemetry.Prompted = true, true
	cfg.Telemetry.Host = host
	require.NoError(t, config.Save(path, cfg))
	return path
}

func runCLI(t *testing.T, stdout io.Writer, args ...string) {
	t.Helper()
	logging.ResetDefault()
	cmd := NewRootCmd(stdout, io.Discard)
	cmd.SetArgs(args)
	require.NoError(t, cmd.Execute())
}

func TestPostHogHostEnvWinsOverSavedHost(t *testing.T) {
	isolateCLI(t)
	savedURL, savedHit := ingestServer(t)
	envURL, envHit := ingestServer(t)
	t.Setenv("AGENTCITY_POSTHOG_TOKEN", "phc"+"_host_override_token")
	t.Setenv("AGENTCITY_POSTHOG_HOST", envURL)
	saveHost(t, savedURL)

	runCLI(t, io.Discard, "version")

	assert.True(t, envHit(), "logs should go to AGENTCITY_POSTHOG_HOST")
	assert.False(t, savedHit(), "logs should not go to the saved host")
}

func TestPostHogHostSavedUsedWhenEnvUnset(t *testing.T) {
	isolateCLI(t)
	savedURL, savedHit := ingestServer(t)
	t.Setenv("AGENTCITY_POSTHOG_TOKEN", "phc"+"_host_override_token")
	t.Setenv("AGENTCITY_POSTHOG_HOST", "")
	saveHost(t, savedURL)

	runCLI(t, io.Discard, "version")

	assert.True(t, savedHit(), "logs should go to the config.yaml host")
}

func TestPostHogHostOverrideIsShownButNotSaved(t *testing.T) {
	isolateCLI(t)
	const saved, override = "https://eu.i.posthog.com", "https://override.example.com"
	t.Setenv("AGENTCITY_POSTHOG_HOST", override)
	path := saveHost(t, saved)

	stdout := &bytes.Buffer{}
	runCLI(t, stdout, "telemetry", "status")
	assert.Contains(t, stdout.String(), "host: "+override)

	runCLI(t, io.Discard, "telemetry", "on")
	cfg, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, saved, cfg.Telemetry.Host)
}
