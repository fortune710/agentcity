package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/daemon/service"
	"github.com/fortune710/agentcity/internal/logging"
)

// TestMain makes sure no test can register a real background service, or see
// the registry and daemon of the person running the tests.
func TestMain(m *testing.M) {
	newServiceManager = func() (service.Manager, error) { return nil, service.ErrUnsupported }
	dir, err := os.MkdirTemp("", "agentcity-home")
	if err == nil {
		err = os.Setenv("AGENTCITY_HOME", dir)
	}
	if err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type fakeService struct {
	calls      []string
	spec       service.Spec
	status     service.Status
	err        error
	installErr error
}

func (f *fakeService) call(name string) error {
	f.calls = append(f.calls, name)
	return f.err
}

func (f *fakeService) Install(_ context.Context, spec service.Spec) error {
	f.spec = spec
	return errors.Join(f.call("install"), f.installErr)
}
func (f *fakeService) Uninstall(context.Context) error { return f.call("uninstall") }
func (f *fakeService) Start(context.Context) error     { return f.call("start") }
func (f *fakeService) Stop(context.Context) error      { return f.call("stop") }
func (f *fakeService) Status(context.Context) (service.Status, error) {
	return f.status, f.err
}

func useFakeService(t *testing.T) *fakeService {
	t.Helper()
	fake := &fakeService{status: service.Status{State: service.NotInstalled, Definition: "/fake/unit"}}
	previous := newServiceManager
	newServiceManager = func() (service.Manager, error) { return fake, nil }
	t.Cleanup(func() { newServiceManager = previous })
	return fake
}

// isolateDaemon gives the test its own home and registry.
func isolateDaemon(t *testing.T) string {
	t.Helper()
	isolateCLI(t)
	home := t.TempDir()
	t.Setenv("AGENTCITY_HOME", home)
	logging.SetDefault(zap.NewNop())
	return home
}

func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	stdout := &bytes.Buffer{}
	cmd := NewRootCmd(stdout, io.Discard)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), err
}

func TestDaemonEnableInstallsThisProgram(t *testing.T) {
	home := isolateDaemon(t)
	fake := useFakeService(t)

	out, err := execute(t, "daemon", "enable")
	require.NoError(t, err)
	assert.Contains(t, out, "starts at login")

	self, err := os.Executable()
	require.NoError(t, err)
	want := []string{"daemon", "run", "--home", home}
	if runtime.GOOS == "windows" {
		want = append(want, "--keep-alive")
	}
	assert.Equal(t, service.Spec{
		Executable: self, Args: want,
		LogDir: filepath.Join(home, "logs"), SearchPath: os.Getenv("PATH"),
	}, fake.spec)
}

func TestDaemonLifecycleCommands(t *testing.T) {
	isolateDaemon(t)
	fake := useFakeService(t)
	for _, verb := range []string{"stop", "start", "disable"} {
		_, err := execute(t, "daemon", verb)
		require.NoError(t, err)
	}
	assert.Equal(t, []string{"stop", "start", "uninstall"}, fake.calls)

	fake.err = service.ErrNotInstalled
	_, err := execute(t, "daemon", "start")
	require.ErrorContains(t, err, "agentcity daemon enable")
	fake.err = assert.AnError
	for _, verb := range []string{"enable", "disable", "stop", "start", "status"} {
		_, err := execute(t, "daemon", verb)
		require.ErrorIs(t, err, assert.AnError, verb)
	}
}

func TestDaemonCommandsWithoutAServiceManager(t *testing.T) {
	isolateDaemon(t) // TestMain leaves services unsupported
	_, err := execute(t, "daemon", "enable")
	require.ErrorIs(t, err, service.ErrUnsupported)

	out, err := execute(t, "daemon", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "not supported")
	assert.Contains(t, out, "not running")
}

func TestDaemonRunAndStatus(t *testing.T) {
	isolateDaemon(t)
	fake := useFakeService(t)
	fake.status = service.Status{State: service.Running, Enabled: true, Definition: "/fake/unit"}
	project := t.TempDir()
	_, err := execute(t, "init", project)
	require.NoError(t, err)
	dir, err := daemon.DefaultDir()
	require.NoError(t, err)
	_, err = daemon.Open(dir).Register(project, "", daemon.SourceInit)
	require.NoError(t, err)
	// A person at a terminal with no saved choice is still not asked.
	prompt := &bytes.Buffer{}
	forceInteractiveConsent(strings.NewReader("y\n"), true, false)
	t.Cleanup(resetConsentHooks)

	// Building a command writes shared flag variables, so it happens first.
	var statusOut bytes.Buffer
	status := NewRootCmd(&statusOut, io.Discard)
	status.SetArgs([]string{"daemon", "status"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	run := NewRootCmd(io.Discard, prompt)
	run.SetArgs([]string{"daemon", "run", "--port", "0"})
	go func() { done <- run.ExecuteContext(ctx) }()
	var state daemon.State
	require.Eventually(t, func() bool {
		var running bool
		state, running, err = daemon.Running(dir)
		return err == nil && running && state.URL != ""
	}, 15*time.Second, 20*time.Millisecond)

	require.NoError(t, status.Execute())
	out := statusOut.String()
	assert.Contains(t, out, "running, starts at login")
	assert.Contains(t, out, "/fake/unit")
	assert.Contains(t, out, state.URL)
	assert.Contains(t, out, "cities:   1")

	cancel()
	require.NoError(t, <-done)
	assert.Empty(t, prompt.String())
}

func TestDaemonRunKeepAliveRunsTheDaemonAsAChild(t *testing.T) {
	home := isolateDaemon(t)
	var got []string
	previous := keepAlive
	keepAlive = func(_ context.Context, program func() *exec.Cmd, _ time.Duration) error {
		got = program().Args[1:]
		return nil
	}
	t.Cleanup(func() { keepAlive = previous })

	_, err := execute(t, "daemon", "run", "--home", home, "--keep-alive")
	require.NoError(t, err)
	assert.Equal(t, []string{"daemon", "run", "--home", home}, got)
}

func TestUntrack(t *testing.T) {
	home := isolateDaemon(t)
	project := t.TempDir()
	_, err := execute(t, "init", project)
	require.NoError(t, err)
	reg := daemon.Open(home)
	_, err = reg.Register(project, "cty_demo", daemon.SourceInit)
	require.NoError(t, err)

	out, err := execute(t, "untrack", "cty_demo")
	require.NoError(t, err)
	assert.Contains(t, out, "Stopped tracking")
	list, err := reg.List()
	require.NoError(t, err)
	assert.Empty(t, list)

	out, err = execute(t, "untrack", project)
	require.NoError(t, err)
	assert.Contains(t, out, "will not be added")
	_, err = execute(t, "untrack", "cty_unknown")
	require.Error(t, err)
}

func mkdir(path string) error { return os.MkdirAll(path, 0o750) }

func TestDaemonStatusWithoutAUserSession(t *testing.T) {
	isolateDaemon(t)
	fake := useFakeService(t)
	fake.err = fmt.Errorf("no systemd user session: %w", service.ErrUnsupported)

	out, err := execute(t, "daemon", "status")
	require.NoError(t, err, "the rest of the status still matters")
	assert.Contains(t, out, "not supported on this system")
	assert.Contains(t, out, "cities:")
}
