package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/logging"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

// syncStopWait is how long `up` waits for a sync to notice it is stopping.
const syncStopWait = 2 * time.Second

// autoSyncer syncs cities as they change. It reads the session afresh each
// time, so that logging in or out takes effect without a restart.
type autoSyncer struct {
	cmd   *cobra.Command
	state string        // see citysync.Options.StateDir
	turn  chan struct{} // one sync at a time, however many cities there are
}

func newAutoSyncer(cmd *cobra.Command) autoSyncer {
	dir, err := daemon.DefaultDir()
	if err != nil {
		dir = "" // then no folder counts as synced before
	}
	return autoSyncer{cmd: cmd, state: dir, turn: make(chan struct{}, 1)}
}

// sync returns what syncs the city in root, laying it out first when refresh
// is set. A folder that only discovery found may be someone else's download, so
// with discovered set it is skipped unless this machine has shared it before.
func (s autoSyncer) sync(root string, refresh, discovered bool) func(context.Context) (citysync.Result, error) {
	return func(ctx context.Context) (citysync.Result, error) {
		client, err := syncClient(s.cmd, "")
		if err != nil {
			return citysync.Result{}, err
		}
		if discovered && !citysync.Synced(s.state, root, client.Host) {
			return citysync.Result{}, citysync.ErrSkipped
		}
		select {
		case s.turn <- struct{}{}:
		case <-ctx.Done():
			return citysync.Result{}, ctx.Err()
		}
		defer func() { <-s.turn }()
		return citysync.Sync(ctx, client, root, citysync.Options{Refresh: refresh, StateDir: s.state})
	}
}

// daemonSync syncs a city the user set up, or has synced before, while they are
// signed in. Anything else it skips.
func (s autoSyncer) daemonSync(c daemon.City) func(context.Context) (citysync.Result, error) {
	discovered := c.Source == daemon.SourceDiscovery
	// The daemon keeps the city.json of the user's own cities; it only reads a
	// discovered one, which is therefore laid out here.
	run := s.sync(c.Path, discovered, discovered)
	said := false
	return func(ctx context.Context) (citysync.Result, error) {
		res, err := run(ctx)
		if errors.Is(err, errSignedOut) || errors.Is(err, errNoServer) {
			if !said {
				logging.FromContext(ctx).Info("daemon.sync_skipped_logged_out",
					zap.String("event", "daemon.sync_skipped_logged_out"), zap.String("city_id", c.CityID))
			}
			said = true
			return res, citysync.ErrSkipped
		}
		said = false
		return res, err
	}
}

// forDaemon is the daemon's sync of one city.
func (s autoSyncer) forDaemon(c daemon.City, reload func()) daemon.CitySync {
	return citysync.NewAuto(citysync.AutoOptions{Root: c.Path, Sync: reloading(s.daemonSync(c), reload)})
}

// reloading calls reload after a sync that brought something in from others.
func reloading(run func(context.Context) (citysync.Result, error), reload func(),
) func(context.Context) (citysync.Result, error) {
	return func(ctx context.Context) (citysync.Result, error) {
		res, err := run(ctx)
		if err == nil && (res.Action == citysync.Pulled || res.Action == citysync.Merged) {
			reload()
		}
		return res, err
	}
}

// announceDaemonSync says at sign-in what the running daemon will now do.
func announceDaemonSync(stdout io.Writer) error {
	dir, err := daemon.DefaultDir()
	if err != nil {
		return nil //nolint:nilerr // signing in worked; this is only a note
	}
	if _, running, err := daemon.Running(dir); err != nil || !running {
		return nil //nolint:nilerr // as above
	}
	_, err = fmt.Fprintln(stdout,
		"The background daemon keeps the cities you set up with init or up in sync from their next change. New ones are private.")
	return err
}
