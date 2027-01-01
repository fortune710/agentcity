package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func goldenSpec() Spec {
	return Spec{
		Executable: "/Users/Jane Doe/bin/agentcity",
		Args:       []string{"daemon", "run"},
		LogDir:     "/Users/Jane Doe/.agentcity/logs",
		SearchPath: "/usr/bin:/opt/a&b",
	}
}

func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func TestLaunchdDefinitionMatchesGolden(t *testing.T) {
	got, err := renderLaunchd(goldenSpec())
	require.NoError(t, err)
	assertGolden(t, "launchd.plist.golden", got)
}

func TestDefinitionsRejectLineBreaks(t *testing.T) {
	_, err := renderLaunchd(Spec{Executable: "/bin/agentcity\n<key>Program</key>"})
	require.Error(t, err)
}

// fakeTool records OS tool calls and fails those whose command line starts
// with a key of fail.
type fakeTool struct {
	calls    []string
	output   map[string]string
	fail     map[string]error
	unloaded bool // between a launchctl bootout and the next bootstrap
}

func (f *fakeTool) run(_ context.Context, name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, line)
	for prefix, err := range f.fail {
		if strings.HasPrefix(line, prefix) {
			return f.output[prefix], err
		}
	}
	switch {
	case strings.HasPrefix(line, "launchctl bootout"):
		f.unloaded = true
	case strings.HasPrefix(line, "launchctl bootstrap"):
		f.unloaded = false
	case strings.HasPrefix(line, "launchctl print ") && f.unloaded:
		return "", errors.New("could not find service")
	}
	for prefix, out := range f.output {
		if strings.HasPrefix(line, prefix) {
			return out, nil
		}
	}
	return "", nil
}

func manager(t *testing.T, goos string, tool *fakeTool) (Manager, string) {
	t.Helper()
	home := t.TempDir()
	m, err := New(Options{GOOS: goos, Home: home, UID: 501, Run: tool.run})
	require.NoError(t, err)
	return m, home
}

func TestLaunchdLifecycle(t *testing.T) {
	ctx := context.Background()
	tool := &fakeTool{output: map[string]string{"launchctl print": "state = running\n"}}
	m, home := manager(t, "darwin", tool)
	plist := filepath.Join(home, "Library", "LaunchAgents", "com.agentcity.daemon.plist")
	spec := goldenSpec()
	spec.LogDir = filepath.Join(home, "logs")

	status, err := m.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, Status{State: NotInstalled, Definition: plist}, status)
	require.ErrorIs(t, m.Start(ctx), ErrNotInstalled)

	require.NoError(t, m.Install(ctx, spec))
	assert.FileExists(t, plist)
	assert.DirExists(t, spec.LogDir)
	assert.Equal(t, []string{
		"launchctl bootout gui/501/com.agentcity.daemon",
		"launchctl print gui/501/com.agentcity.daemon",
		"launchctl enable gui/501/com.agentcity.daemon",
		"launchctl bootstrap gui/501 " + plist,
	}, tool.calls)

	status, err = m.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, Status{State: Running, Enabled: true, Definition: plist}, status)

	tool.calls = nil
	require.NoError(t, m.Stop(ctx))
	assert.Contains(t, tool.calls, "launchctl bootout gui/501/com.agentcity.daemon")

	require.NoError(t, m.Uninstall(ctx))
	assert.NoFileExists(t, plist)
	require.NoError(t, m.Uninstall(ctx), "removing twice is fine")
}

func TestLaunchdStartLoadsAStoppedAgent(t *testing.T) {
	tool := &fakeTool{fail: map[string]error{"launchctl print": errors.New("not loaded")}}
	m, home := manager(t, "darwin", tool)
	require.NoError(t, m.Install(context.Background(), Spec{Executable: "/bin/agentcity", LogDir: home}))

	status, err := m.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Stopped, status.State)

	tool.calls = nil
	require.NoError(t, m.Start(context.Background()))
	require.Len(t, tool.calls, 4)
	assert.Equal(t, "launchctl enable gui/501/com.agentcity.daemon", tool.calls[1], "a disabled agent cannot load")
	assert.True(t, strings.HasPrefix(tool.calls[2], "launchctl bootstrap gui/501 "))
	assert.Equal(t, "launchctl kickstart gui/501/com.agentcity.daemon", tool.calls[3])

	tool.calls = nil
	require.NoError(t, m.Stop(context.Background()))
	assert.Len(t, tool.calls, 1, "a stopped agent is not booted out again")
}

func TestNewRejectsUnknownOS(t *testing.T) {
	_, err := New(Options{GOOS: "plan9", Home: t.TempDir()})
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestExecRunnerReturnsOutput(t *testing.T) {
	out, err := execRunner(context.Background(), "go", "env", "GOOS")
	require.NoError(t, err)
	assert.NotEmpty(t, strings.TrimSpace(out))

	_, err = execRunner(context.Background(), "go", "no-such-subcommand")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no-such-subcommand")
}

func TestLaunchdReportsToolAndFileFailures(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")

	tool := &fakeTool{fail: map[string]error{"launchctl bootstrap": boom}}
	m, home := manager(t, "darwin", tool)
	require.ErrorIs(t, m.Install(ctx, Spec{Executable: "/bin/agentcity", LogDir: home}), boom)

	tool.fail = map[string]error{"launchctl kickstart": boom}
	require.ErrorIs(t, m.Start(ctx), boom)
	tool.fail = map[string]error{"launchctl bootout": boom}
	require.ErrorIs(t, m.Stop(ctx), boom)
	require.ErrorIs(t, m.Uninstall(ctx), boom, "a running agent is not orphaned")

	require.Error(t, m.Install(ctx, Spec{Executable: "bad\x00path"}))
	file := filepath.Join(home, "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	require.Error(t, m.Install(ctx, Spec{Executable: "/bin/agentcity", LogDir: file}))
}

func TestLaunchdInstallStopsRetryingWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tool := &fakeTool{fail: map[string]error{"launchctl bootstrap": errors.New("busy")}}
	m, home := manager(t, "darwin", tool)
	require.ErrorIs(t, m.Install(ctx, Spec{Executable: "/bin/agentcity", LogDir: home}), context.Canceled)
}

// slowAgent behaves like launchd with an agent that takes a while to exit:
// bootout returns at once and the job stays loaded for lingering more prints.
func slowAgent(lingering int, bootoutErr error) Runner {
	loaded, stopping, left := true, false, 0
	return func(_ context.Context, _ string, args ...string) (string, error) {
		switch args[0] {
		case "bootout":
			stopping, left = true, lingering
			return "", bootoutErr
		case "print":
			if stopping && left == 0 {
				loaded = false
			}
			if stopping {
				left--
			}
			if !loaded {
				return "", errors.New("could not find service")
			}
			return "state = running\n", nil
		case "bootstrap":
			if loaded {
				return "", errors.New("5: Input/output error")
			}
			loaded, stopping = true, false
		}
		return "", nil
	}
}

func quickPolls(t *testing.T) {
	t.Helper()
	poll, limit := launchdPoll, launchdExitTimeout
	// Windows timers tick every 15 ms, so waiting tests need a generous limit.
	launchdPoll, launchdExitTimeout = time.Millisecond, 10*time.Second
	t.Cleanup(func() { launchdPoll, launchdExitTimeout = poll, limit })
}

func slowLaunchd(t *testing.T, run Runner) (Manager, Spec) {
	t.Helper()
	quickPolls(t)
	home := t.TempDir()
	m, err := New(Options{GOOS: "darwin", Home: home, UID: 501, Run: run})
	require.NoError(t, err)
	return m, Spec{Executable: "/bin/agentcity", LogDir: home}
}

func TestLaunchdWaitsForASlowAgentToExit(t *testing.T) {
	ctx := context.Background()
	m, spec := slowLaunchd(t, slowAgent(20, nil))
	require.NoError(t, m.Install(ctx, spec), "reinstalling over a running agent")

	require.NoError(t, m.Stop(ctx))
	require.NoError(t, m.Start(ctx))
	status, err := m.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, Running, status.State)
}

func TestLaunchdTreatsAPendingBootoutAsStopping(t *testing.T) {
	m, _ := slowLaunchd(t, slowAgent(3, errors.New("exit status 36: Boot-out failed: 36: Operation now in progress")))
	require.NoError(t, m.Stop(context.Background()))
}

func TestLaunchdReportsAnAgentThatWillNotExit(t *testing.T) {
	m, _ := slowLaunchd(t, slowAgent(1<<30, nil))
	launchdExitTimeout = 200 * time.Millisecond
	require.ErrorContains(t, m.Stop(context.Background()), "still running")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, m.Stop(ctx), context.Canceled)
}

func TestLaunchdSeesAnAgentTheUserDisabled(t *testing.T) {
	for _, value := range []string{"disabled", "true"} { // newer and older macOS
		tool := &fakeTool{output: map[string]string{
			"launchctl print-disabled": "disabled services = {\n\t\"com.agentcity.daemon\" => " + value + "\n}\n",
		}}
		m, home := manager(t, "darwin", tool)
		require.NoError(t, m.Install(context.Background(), Spec{Executable: "/bin/agentcity", LogDir: home}))

		status, err := m.Status(context.Background())
		require.NoError(t, err)
		assert.False(t, status.Enabled, value)
	}
}
