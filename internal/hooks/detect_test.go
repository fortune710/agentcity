package hooks

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

// isolateAgents hides the developer's own agent installs from detection.
func isolateAgents(t *testing.T) (home, bin string) {
	t.Helper()
	home, bin = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", bin)
	return home, bin
}

func detectedAgents(t *testing.T, root string) []string {
	t.Helper()
	found, err := DetectAgents(root)
	require.NoError(t, err)
	agents := make([]string, 0, len(found))
	for _, d := range found {
		agents = append(agents, d.Agent)
	}
	return agents
}

func TestDetectAgentsInstalledInHome(t *testing.T) {
	cases := map[string][]string{
		".claude":                 {AgentClaude},
		".codex":                  {AgentCodex},
		".cursor":                 {AgentCursor},
		".gemini/config":          {AgentAntigravity},
		".gemini/antigravity":     {AgentAntigravity},
		".gemini/antigravity-cli": {AgentAntigravity},
		".gemini/antigravity-ide": {AgentAntigravity},
		".gemini":                 {},
	}
	for dir, want := range cases {
		t.Run(dir, func(t *testing.T) {
			home, _ := isolateAgents(t)
			require.NoError(t, os.MkdirAll(filepath.Join(home, filepath.FromSlash(dir)), 0o750))
			assert.Equal(t, want, detectedAgents(t, t.TempDir()))
		})
	}
}

func TestDetectAgentsOnPath(t *testing.T) {
	_, bin := isolateAgents(t)
	name := "agy"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o700)) //nolint:gosec
	assert.Equal(t, []string{AgentAntigravity}, detectedAgents(t, t.TempDir()))
}

func TestDetectAgentsLogsResult(t *testing.T) {
	home, _ := isolateAgents(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".codex"), 0o750))
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	detectedAgents(t, t.TempDir())

	entries := logs.FilterMessage("hooks.detected").All()
	require.Len(t, entries, 1)
	assert.Equal(t, []any{AgentCodex}, entries[0].ContextMap()["agents"])
	assert.Contains(t, entries[0].ContextMap(), "duration_ms")
}
