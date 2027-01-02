package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/daemon/service"
)

func registered(t *testing.T, home string) map[string]daemon.Source {
	t.Helper()
	list, err := daemon.Open(home).List()
	require.NoError(t, err)
	got := map[string]daemon.Source{}
	for _, c := range list {
		got[filepath.Base(c.Path)] = c.Source
	}
	return got
}

// releasedBuild makes the test look like a person at a terminal running a release.
func releasedBuild(t *testing.T) {
	t.Helper()
	previous := version
	version = "1.2.3"
	t.Cleanup(func() { version = previous })
	forceInteractiveConsent(strings.NewReader("n\n"), true, false)
	t.Setenv("AGENTCITY_DAEMON", "")
}

func TestInitRegistersTheCity(t *testing.T) {
	home := isolateDaemon(t)
	project := filepath.Join(t.TempDir(), "shop")
	require.NoError(t, mkdir(project))
	_, err := execute(t, "init", project)
	require.NoError(t, err)
	assert.Equal(t, map[string]daemon.Source{"shop": daemon.SourceInit}, registered(t, home))

	// Adding hooks to an existing city registers it too.
	_, err = execute(t, "untrack", project)
	require.NoError(t, err)
	_, err = execute(t, "init", project, "--hooks")
	require.NoError(t, err)
	assert.Equal(t, map[string]daemon.Source{"shop": daemon.SourceInit}, registered(t, home))
}

func TestFirstInitOfAReleaseSetsUpTheDaemonOnce(t *testing.T) {
	isolateDaemon(t)
	fake := useFakeService(t)
	releasedBuild(t)

	out, err := execute(t, "init", t.TempDir())
	require.NoError(t, err)
	assert.Contains(t, out, "agentcity daemon disable")
	require.Equal(t, []string{"install"}, fake.calls)
	assert.Equal(t, "run", fake.spec.Args[1])

	out, err = execute(t, "init", t.TempDir())
	require.NoError(t, err)
	assert.NotContains(t, out, "daemon")
	assert.Equal(t, []string{"install"}, fake.calls)
}

func TestFirstRunLeavesTheServiceAlone(t *testing.T) {
	cases := map[string]func(t *testing.T, fake *fakeService){
		"development build": func(_ *testing.T, _ *fakeService) { version = "dev" },
		"opted out":         func(t *testing.T, _ *fakeService) { t.Setenv("AGENTCITY_DAEMON", "Off") },
		"not a terminal": func(_ *testing.T, _ *fakeService) {
			forceInteractiveConsent(strings.NewReader(""), false, false)
		},
		"CI": func(_ *testing.T, _ *fakeService) {
			forceInteractiveConsent(strings.NewReader(""), true, true)
		},
		"already installed": func(_ *testing.T, fake *fakeService) { fake.status.State = service.Stopped },
		"disabled before": func(t *testing.T, fake *fakeService) {
			_, err := execute(t, "daemon", "disable")
			require.NoError(t, err)
			fake.calls = nil
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			isolateDaemon(t)
			fake := useFakeService(t)
			releasedBuild(t)
			arrange(t, fake)
			_, err := execute(t, "init", t.TempDir())
			require.NoError(t, err)
			assert.Empty(t, fake.calls)
		})
	}
}

func TestFirstRunSurvivesAFailedInstall(t *testing.T) {
	isolateDaemon(t)
	fake := useFakeService(t)
	fake.installErr = assert.AnError
	releasedBuild(t)

	out, err := execute(t, "init", t.TempDir())
	require.NoError(t, err)
	assert.Contains(t, out, "agentcity daemon enable")
	// It is offered once; the message says how to try again.
	_, err = execute(t, "init", t.TempDir())
	require.NoError(t, err)
	assert.Equal(t, []string{"install"}, fake.calls)
}

// startDaemon runs `daemon run` until the test ends and returns its URL.
func startDaemon(t *testing.T, home string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	run := NewRootCmd(io.Discard, io.Discard)
	run.SetArgs([]string{"daemon", "run", "--port", "0"})
	go func() { done <- run.ExecuteContext(ctx) }()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-done)
	})
	var state daemon.State
	require.Eventually(t, func() bool {
		var running bool
		var err error
		state, running, err = daemon.Running(home)
		return err == nil && running && state.URL != ""
	}, 15*time.Second, 20*time.Millisecond)
	return state.URL
}

func TestUpLeavesServingToTheRunningDaemon(t *testing.T) {
	home := isolateDaemon(t)
	project := filepath.Join(os.Getenv("HOME"), "code", "shop")
	require.NoError(t, mkdir(project))
	_, err := execute(t, "init", project)
	require.NoError(t, err)
	_, err = execute(t, "untrack", project)
	require.NoError(t, err)
	url := startDaemon(t, home)

	for _, args := range [][]string{{"up", project}, {"up", project, "--demo"}, {"up", "--all"}} {
		out, err := execute(t, args...)
		require.NoError(t, err)
		assert.Contains(t, out, url, args)
		assert.Contains(t, out, "--standalone", args)
	}

	// The link opens the city of the folder `up` was run for, not another one.
	out, err := execute(t, "up", project)
	require.NoError(t, err)
	id, err := daemon.Open(home).ViewID(project)
	require.NoError(t, err)
	require.NotEmpty(t, id)
	assert.Contains(t, out, url+"?city="+id)
	require.Eventually(t, func() bool {
		res, err := http.Get(url + "/api/cities") // #nosec G107 -- local test server
		if err != nil {
			return false
		}
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		return err == nil && strings.Contains(string(body), id)
	}, 15*time.Second, 50*time.Millisecond, "the daemon serves it under that id")
	assert.Equal(t, map[string]daemon.Source{"shop": daemon.SourceUp}, registered(t, home))
}

func TestUpStandaloneServesBesideTheDaemon(t *testing.T) {
	home := isolateDaemon(t)
	project := t.TempDir()
	_, err := execute(t, "init", project)
	require.NoError(t, err)
	url := startDaemon(t, home)

	ctx, cancel := context.WithCancel(context.Background())
	stdout := &syncBuffer{}
	done := make(chan error, 1)
	up := NewRootCmd(stdout, io.Discard)
	up.SetArgs([]string{"up", project, "--standalone"})
	go func() { done <- up.ExecuteContext(ctx) }()
	own := waitForUpURL(t, stdout, 8*time.Second)
	assert.NotEqual(t, url, own)
	cancel()
	require.NoError(t, <-done)
}
