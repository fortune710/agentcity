package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

func isolateCLI(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("AGENTCITY_TELEMETRY", "")
	logging.ResetDefault()
	t.Cleanup(logging.ResetDefault)
	resetConsentHooks()
	forceInteractiveConsent(strings.NewReader(""), false, false)
	t.Cleanup(resetConsentHooks)
	return home
}

func TestConsentYesSavesEnabled(t *testing.T) {
	home := isolateCLI(t)
	forceInteractiveConsent(strings.NewReader("y\n"), true, false)

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.True(t, cfg.Telemetry.Enabled)
	assert.True(t, cfg.Telemetry.Prompted)
	assert.NotEmpty(t, cfg.Telemetry.InstallID)
	assert.Contains(t, stderr.String(), "telemetry")
	assert.Contains(t, stderr.String(), "file contents")
}

func TestConsentEnterDefaultsYes(t *testing.T) {
	home := isolateCLI(t)
	forceInteractiveConsent(strings.NewReader("\n"), true, false)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.True(t, cfg.Telemetry.Enabled)
	assert.True(t, cfg.Telemetry.Prompted)
}

func TestConsentNoSavesDisabled(t *testing.T) {
	home := isolateCLI(t)
	forceInteractiveConsent(strings.NewReader("N\n"), true, false)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.False(t, cfg.Telemetry.Enabled)
	assert.True(t, cfg.Telemetry.Prompted)
}

func TestConsentSecondRunDoesNotReprompt(t *testing.T) {
	home := isolateCLI(t)
	in := &countingReader{r: strings.NewReader("y\n")}
	forceInteractiveConsent(in, true, false)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())
	require.Equal(t, 1, in.reads)

	logging.ResetDefault()
	in2 := &countingReader{r: strings.NewReader("n\n")}
	forceInteractiveConsent(in2, true, false)
	cmd = NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, 0, in2.reads)

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.True(t, cfg.Telemetry.Enabled)
}

func TestConsentSkippedWhenCIOrNonTTY(t *testing.T) {
	home := isolateCLI(t)
	in := &countingReader{r: strings.NewReader("y\n")}
	forceInteractiveConsent(in, false, false)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, 0, in.reads)

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.False(t, cfg.Telemetry.Enabled)
	assert.False(t, cfg.Telemetry.Prompted)

	logging.ResetDefault()
	inCI := &countingReader{r: strings.NewReader("y\n")}
	forceInteractiveConsent(inCI, true, true)
	cmd = NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, 0, inCI.reads)
}

func TestHookNeverPromptsAndExitsZero(t *testing.T) {
	isolateCLI(t)
	in := &countingReader{r: strings.NewReader("y\n")}
	forceInteractiveConsent(in, true, false)

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, stderr)
	cmd.SetArgs([]string{"hook"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, 0, in.reads)
	assert.Empty(t, stdout.String())
	assert.Empty(t, stderr.String())
}

func TestZeroOTLPBeforeConsent(t *testing.T) {
	isolateCLI(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("AGENTCITY_POSTHOG_TOKEN", "phc"+"_consent_gate_token")
	t.Setenv("AGENTCITY_POSTHOG_HOST", srv.URL)
	forceInteractiveConsent(strings.NewReader("n\n"), true, false)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())
	assert.Equal(t, int32(0), hits.Load())
}

func TestConsentLogsPromptedAndUpdated(t *testing.T) {
	isolateCLI(t)
	core, logs := observer.New(zap.InfoLevel)
	logging.SetDefault(zap.New(core))
	forceInteractiveConsent(strings.NewReader("Y\n"), true, false)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	require.NotEmpty(t, logs.FilterMessage("telemetry.consent_prompted").All())
	updated := logs.FilterMessage("telemetry.consent_updated").All()
	require.NotEmpty(t, updated)
	got := map[string]string{}
	var enabled bool
	for _, f := range updated[0].Context {
		got[f.Key] = f.String
		if f.Key == "enabled" {
			enabled = f.Integer == 1
		}
	}
	assert.Equal(t, "first_run", got["source"])
	assert.True(t, enabled)
	assert.NotEmpty(t, got["user_id"])
}

type countingReader struct {
	r     io.Reader
	reads int
}

func (c *countingReader) Read(p []byte) (int, error) {
	c.reads++
	return c.r.Read(p)
}

func TestNonInteractiveEnvOnEnablesShippingGate(t *testing.T) {
	home := isolateCLI(t)
	t.Setenv("AGENTCITY_TELEMETRY", "on")
	forceInteractiveConsent(strings.NewReader("n\n"), false, true)

	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.True(t, config.ResolveEnabled(cfg, config.ResolveOpts{Env: "on", CI: true}))
	_, err = os.Stat(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	assert.True(t, err == nil || os.IsNotExist(err))
}
