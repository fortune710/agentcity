package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/auth"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/logging"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

func newSyncCmd(stdout io.Writer) *cobra.Command {
	var host string
	var all, dryRun bool
	cmd := &cobra.Command{
		Use:   "sync [path]",
		Short: "Share a city with the sync server",
		Long: "Send a city's layout and line counts to the sync server, and take what\n" +
			"others have changed. Source code is never sent. In a git repository only\n" +
			"committed files are shared. A new city is private.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if all && len(args) > 0 {
				return errors.New("give a path or --all, not both")
			}
			client, err := syncClient(cmd, host)
			if err != nil {
				return err
			}
			dir, err := daemon.DefaultDir()
			if err != nil {
				return err
			}
			ctx := logging.IntoContext(cmd.Context(), logging.L())
			options := citysync.Options{DryRun: dryRun, Refresh: true, StateDir: dir}
			if !all {
				root := "."
				if len(args) == 1 {
					root = args[0]
				}
				return syncFolder(ctx, stdout, client, root, options)
			}
			return syncAll(ctx, stdout, client, options)
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "Address of the sync server")
	cmd.Flags().BoolVar(&all, "all", false, "Sync every tracked city")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Say what would be sent, and send nothing")
	return cmd
}

var errSignedOut = errors.New("not signed in")

// syncClient signs requests with the session kept for the server.
func syncClient(cmd *cobra.Command, host string) (*citysync.Client, error) {
	a, err := openAccount(cmd, host)
	if err != nil {
		return nil, err
	}
	session, err := a.store.Load(a.api.Host)
	if errors.Is(err, auth.ErrNoCredential) {
		return nil, fmt.Errorf("%w to %s: run agentcity login", errSignedOut, a.api.Host)
	}
	if err != nil {
		return nil, err
	}
	return &citysync.Client{Host: a.api.Host, Token: session.Token, Header: a.api.Header}, nil
}

// syncAll syncs each tracked city, going on past those that fail.
func syncAll(ctx context.Context, stdout io.Writer, client *citysync.Client, options citysync.Options) error {
	cities, err := daemon.Open(options.StateDir).List()
	if err != nil {
		return err
	}
	failed := 0
	for _, c := range cities {
		// A folder that only discovery found may be someone else's download, so
		// it is not uploaded until its user has synced it by name.
		if c.Source == daemon.SourceDiscovery && !citysync.Synced(options.StateDir, c.Path, client.Host) {
			if _, err := fmt.Fprintf(stdout, "skipped %s: found by discovery, sync it by path first\n", c.Path); err != nil {
				return err
			}
			continue
		}
		if err := syncFolder(ctx, stdout, client, c.Path, options); err != nil {
			failed++
			if _, err := fmt.Fprintf(stdout, "%s: %v\n", c.Path, err); err != nil {
				return err
			}
		}
	}
	switch failed {
	case 0:
		return nil
	case 1:
		return errors.New("1 city could not be synced")
	}
	return fmt.Errorf("%d cities could not be synced", failed)
}

func syncFolder(ctx context.Context, stdout io.Writer, client *citysync.Client, root string,
	options citysync.Options,
) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	res, err := citysync.Sync(ctx, client, root, options)
	if err != nil {
		return explainSync(err, client.Host, res.CityID, root)
	}
	name := filepath.Base(root)
	if stored, err := citybuild.Load(root); err == nil {
		name = stored.Name
	}
	_, err = fmt.Fprintf(stdout, "%s: %s\n", name, describeSync(res, options.DryRun))
	return err
}

// explainSync says what the user can do about a failed sync.
func explainSync(err error, host, cityID, root string) error {
	switch {
	case errors.Is(err, fs.ErrNotExist) && cityID == "":
		return fmt.Errorf("no city in %s: run agentcity init first: %w", root, err)
	case errors.Is(err, citysync.ErrUnauthorized):
		return fmt.Errorf("sign in again with agentcity login: %w", err)
	case errors.Is(err, citysync.ErrForbidden):
		return fmt.Errorf("city %s is someone else's, so ask its owner to add you: %w", cityID, err)
	case errors.Is(err, citysync.ErrNotFound):
		return fmt.Errorf("%s has no city %s, which may belong to another server (see --host): %w", host, cityID, err)
	}
	return fmt.Errorf("sync: %w", err)
}

func describeSync(res citysync.Result, dryRun bool) string {
	size := strconv.FormatFloat(float64(res.Uploaded)/1000, 'f', 1, 64) + " kB"
	buildings, changes := count(res.Lots, "building"), count(res.Changes, "change")
	if dryRun {
		switch res.Action {
		case citysync.Created:
			return "would send " + buildings + ". Nothing was sent."
		case citysync.UpToDate, citysync.Pulled:
			return "nothing to send."
		}
		return "would send " + changes + ". Nothing was sent."
	}
	version := "version " + strconv.FormatInt(res.Version, 10)
	switch res.Action {
	case citysync.Created:
		return fmt.Sprintf("first sync, %s, %s sent. City %s is private.", buildings, size, res.CityID)
	case citysync.Patched:
		return fmt.Sprintf("sent %s (%s), now %s.", changes, size, version)
	case citysync.Pulled:
		return "took the server's newer " + version + "."
	case citysync.Merged:
		return fmt.Sprintf("the city had changed: merged and sent %s (%s), now %s.", changes, size, version)
	}
	return "up to date (" + version + ")."
}

func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return strconv.Itoa(n) + " " + noun
}
