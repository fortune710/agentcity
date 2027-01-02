package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/daemon"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

func subcommand(t *testing.T, path ...string) *cobra.Command {
	t.Helper()
	cmd, _, err := NewRootCmd(io.Discard, io.Discard).Find(path)
	require.NoError(t, err)
	return cmd
}

// startUp runs `up` until the test ends and waits for it to serve.
func startUp(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stdout := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		cmd := NewRootCmd(stdout, &syncBuffer{})
		cmd.SetContext(ctx)
		cmd.SetArgs(append([]string{"up", "--port", "0", "--host", "127.0.0.1", "--standalone"}, args...))
		done <- cmd.Execute()
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Error("up did not shut down")
		}
	})
	waitForUpURL(t, stdout, 10*time.Second)
}

func TestUpSyncsOnlyWhenAsked(t *testing.T) {
	isolateDaemon(t)
	home, _ := isolateAuth(t)
	root := project(t)
	srv := newSyncServer(t, home)
	srv.command = "up"

	t.Run("without the flag", func(t *testing.T) {
		startUp(t, root)
		require.NoError(t, os.WriteFile(filepath.Join(root, "util.go"), []byte("package main\n"), 0o600))
		time.Sleep(time.Second)
		assert.Empty(t, srv.seen(), "signed in, but nothing leaves the machine")
	})
	t.Run("with --auto-sync", func(t *testing.T) {
		startUp(t, root, "--auto-sync")
		require.Eventually(t, func() bool { return len(srv.seen()) > 0 }, 10*time.Second, 20*time.Millisecond)
		assert.Equal(t, "POST /v1/cities", srv.seen()[0])
	})
}

func TestUpAutoSyncNeedsALoginAndOneCity(t *testing.T) {
	isolateDaemon(t)
	isolateAuth(t)
	root := project(t)

	_, err := execute(t, "up", root, "--auto-sync")
	require.ErrorContains(t, err, "no server named")
	t.Setenv("AGENTCITY_SERVER", "https://city.example.com")
	_, err = execute(t, "up", root, "--auto-sync")
	require.ErrorContains(t, err, "agentcity login")
	_, err = execute(t, "up", "--all", "--auto-sync")
	require.ErrorContains(t, err, "--all")
}

func TestTheDaemonSyncsOnlyForASignedInUsersOwnCities(t *testing.T) {
	isolateDaemon(t)
	home, logs := isolateAuth(t)
	root := project(t)
	ctx := context.Background()
	syncer := newAutoSyncer(subcommand(t, "daemon", "run"))
	run := func(source daemon.Source) (citysync.Result, error) {
		return syncer.daemonSync(daemon.City{Path: root, Source: source})(ctx)
	}

	signedOut := syncer.daemonSync(daemon.City{Path: root, Source: daemon.SourceInit})
	for range 3 {
		_, err := signedOut(ctx)
		require.ErrorIs(t, err, citysync.ErrSkipped)
	}
	assert.Equal(t, 1, logs.FilterMessage("daemon.sync_skipped_logged_out").Len(), "said once")

	srv := newSyncServer(t, home)
	srv.command = "daemon run"
	_, err := run(daemon.SourceDiscovery)
	require.ErrorIs(t, err, citysync.ErrSkipped, "a folder that was only discovered is not uploaded")
	assert.Empty(t, srv.seen())
	// Nor is one that arrived with the notes of someone else's sync.
	require.NoError(t, os.WriteFile(filepath.Join(root, ".agentcity", "sync.json"), []byte("{}"), 0o600))
	_, err = run(daemon.SourceDiscovery)
	require.ErrorIs(t, err, citysync.ErrSkipped)
	assert.Empty(t, srv.seen())

	res, err := run(daemon.SourceInit)
	require.NoError(t, err)
	assert.Equal(t, citysync.Created, res.Action)
	assert.True(t, strings.HasPrefix(res.CityID, "cty_"))

	// Once its user has synced it, a discovered folder is kept up to date.
	_, err = run(daemon.SourceDiscovery)
	require.NoError(t, err)
}

func TestLoginSaysTheDaemonWillNowSync(t *testing.T) {
	home := isolateDaemon(t)
	isolateAuth(t)
	cloud := newCloud(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(ctx, daemon.SupervisorOptions{
			Registry: daemon.Open(home), Discovery: daemon.DiscoveryOptions{Home: t.TempDir()},
		})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	require.Eventually(t, func() bool {
		_, running, err := daemon.Running(home)
		return running && err == nil
	}, 10*time.Second, 20*time.Millisecond)

	out, err := execute(t, "login", "--host", cloud.url)
	require.NoError(t, err)
	assert.Contains(t, out, "background daemon keeps")
}
