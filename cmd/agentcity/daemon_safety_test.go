package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/daemon/service"
)

// A service does not see this shell, so an opt-out goes with it.
func TestTheServiceKeepsAnOptOut(t *testing.T) {
	for name, optOut := range map[string]func(*testing.T) []string{
		"environment": func(t *testing.T) []string { t.Setenv("AGENTCITY_TELEMETRY", "off"); return nil },
		"flag":        func(*testing.T) []string { return []string{"--telemetry", "off"} },
	} {
		t.Run(name, func(t *testing.T) {
			isolateDaemon(t)
			fake := useFakeService(t)
			_, err := execute(t, append(optOut(t), "daemon", "enable")...)
			require.NoError(t, err)
			at := slices.Index(fake.spec.Args, "--telemetry")
			require.GreaterOrEqual(t, at, 0, fake.spec.Args)
			assert.Equal(t, "off", fake.spec.Args[at+1])
		})
	}
}

// startForeground runs `daemon run` as someone would at a terminal.
func startForeground(t *testing.T, home string) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := NewRootCmd(io.Discard, io.Discard)
	cmd.SetArgs([]string{"daemon", "run", "--port", "0"})
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	stop := func() {
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
			done <- nil
		case <-time.After(15 * time.Second):
			t.Error("the daemon did not stop")
		}
	}
	t.Cleanup(stop)
	require.Eventually(t, func() bool {
		state, running, err := daemon.Running(home)
		return err == nil && running && state.URL != ""
	}, 15*time.Second, 20*time.Millisecond)
	return stop
}

func TestStopAndEnableSayWhenADaemonRunsByHand(t *testing.T) {
	home := isolateDaemon(t)
	fake := useFakeService(t)
	stopWait = 200 * time.Millisecond
	startForeground(t, home)

	// Commands are built after the daemon's, which shares their flag variables.
	_, err := execute(t, "daemon", "stop")
	require.ErrorContains(t, err, "started by hand")
	_, err = execute(t, "daemon", "enable")
	require.ErrorContains(t, err, "started by hand")
	assert.NotContains(t, fake.calls, "install")

	// Enabling again while the service's own daemon runs is an upgrade.
	fake.status.State = service.Running
	_, err = execute(t, "daemon", "enable")
	require.NoError(t, err)
}

func TestStatusSaysWhenAgentHooksCannotReachTheDaemon(t *testing.T) {
	home := isolateDaemon(t)
	useFakeService(t)
	startForeground(t, home) // on a port of its own, not the configured one

	out, err := execute(t, "daemon", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "agent hooks post to port 4747")
}

func TestTheDaemonListensOnlyOnThisMachine(t *testing.T) {
	home := isolateDaemon(t)
	path := mustConfigPath()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("host: 0.0.0.0\n"), 0o600))
	startForeground(t, home)

	state, _, err := daemon.Running(home)
	require.NoError(t, err)
	assert.Contains(t, state.URL, "127.0.0.1")
}
