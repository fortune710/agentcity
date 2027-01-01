package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/config"
)

func saveConsent(t *testing.T, enabled bool) {
	t.Helper()
	path, err := config.DefaultPath()
	require.NoError(t, err)
	cfg, err := config.Load(path)
	require.NoError(t, err)
	cfg.Telemetry.Enabled, cfg.Telemetry.Prompted = enabled, true
	require.NoError(t, config.Save(path, cfg))
}

func TestAWithdrawnConsentIsNoticedWhileRunning(t *testing.T) {
	isolateCLI(t)
	previous := consentRecheck
	consentRecheck = 0
	t.Cleanup(func() { consentRecheck = previous })
	saveConsent(t, true)
	allowed := stillConsented("", false, false)
	assert.True(t, allowed())
	saveConsent(t, false)
	assert.False(t, allowed())
}
