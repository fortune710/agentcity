package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/localserver"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/protocol"
	citysync "github.com/fortune710/agentcity/internal/sync"
	"github.com/fortune710/agentcity/internal/watcher"
)

func newUpCmd(stdout io.Writer) *cobra.Command {
	var port int
	var host string
	var openBrowser bool
	var all bool
	var demo bool
	var standalone bool
	var autoSync bool
	var roots []string
	cmd := &cobra.Command{
		Use:     "up [path]",
		Aliases: []string{"serve"},
		Short:   "Start the local city server",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(mustConfigPath())
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("port") {
				port = cfg.Port
			}
			if host == "" {
				host = cfg.Host
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			if autoSync {
				if all {
					return errors.New("--auto-sync syncs the one city being served: leave out --all")
				}
				if _, err := syncClient(cmd, ""); err != nil {
					return err
				}
			}

			var cityRoots []string
			if all {
				search := roots
				if len(search) == 0 {
					search = cfg.ScanRoots
				}
				if len(search) == 0 {
					home, err := os.UserHomeDir()
					if err != nil {
						return err
					}
					search = []string{home}
				}
				found, err := discoverCities(search, cfg.SkipPersonalRoots)
				if err != nil {
					return err
				}
				for _, f := range found {
					cityRoots = append(cityRoots, f.Path)
				}
				if len(cityRoots) == 0 {
					return fmt.Errorf("no cities found for --all")
				}
			} else {
				root := "."
				if len(args) == 1 {
					root = args[0]
				}
				abs, err := filepath.Abs(root)
				if err != nil {
					return err
				}
				cityRoots = []string{abs}
			}

			active := cityRoots[0]
			prev, err := citybuild.Load(active)
			if err != nil {
				return err
			}
			// The daemon serves every registered city.
			if all {
				for _, root := range cityRoots {
					registerCity(ctx, root, "", daemon.SourceDiscovery)
				}
			} else {
				registerCity(ctx, active, prev.CityID, daemon.SourceUp)
			}
			if url := daemonURL(); url != "" {
				changed := cmd.Flags().Changed
				if !standalone && !changed("port") && !changed("host") && len(roots) == 0 {
					switch {
					case demo:
						url += "?demo=1"
					case !all:
						url = cityURL(url, active)
					}
					if openBrowser {
						_ = openURL(url)
					}
					note := ""
					if autoSync {
						note = "It also keeps this city in sync while you are signed in.\n"
					}
					_, err := fmt.Fprintf(stdout, "The AgentCity daemon already serves your cities at %s\n"+
						"%sUse --standalone to run a separate server.\n", url, note)
					return err
				}
				if !changed("port") {
					port = 0 // the daemon has the usual port
				}
			}
			c, _, fileMetrics, err := citybuild.Rebuild(active, prev)
			if err != nil {
				return err
			}
			_ = citybuild.Write(active, c)
			snap := citybuild.Snapshot(c, fileMetrics)

			var citiesHandler http.HandlerFunc
			if all {
				citiesHandler = func(w http.ResponseWriter, _ *http.Request) {
					type opt struct {
						ID   string `json:"id"`
						Name string `json:"name"`
						Path string `json:"path"`
					}
					list := make([]opt, 0, len(cityRoots))
					for i, p := range cityRoots {
						name := filepath.Base(p)
						if cc, err := citybuild.Load(p); err == nil {
							name = cc.Name
						}
						list = append(list, opt{ID: fmt.Sprintf("c%d", i), Name: name, Path: p})
					}
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(list)
				}
			}

			w, err := watcher.New(watcher.Options{Root: active, Debounce: 100 * time.Millisecond})
			if err != nil {
				return err
			}
			defer func() { _ = w.Close() }()

			prefs, invalid := localserver.Preferences(cfg.Visual).Normalized()
			if len(invalid) > 0 {
				logging.FromContext(ctx).Warn("preferences.invalid",
					zap.String("event", "preferences.invalid"),
					zap.Strings("fields", invalid),
				)
			}

			srv, err := localserver.Listen(localserver.Options{
				Host:          host,
				Port:          port,
				Snapshot:      snap,
				Root:          active,
				CityID:        c.CityID,
				Preferences:   prefs,
				CitiesHandler: citiesHandler,
				MoveHints:     w,
			})
			if err != nil {
				return err
			}
			defer func() { _ = srv.Close() }()

			url := srv.URL()
			if demo {
				url += "?demo=1"
			}
			_, _ = fmt.Fprintf(stdout, "Serving %s at %s\n", active, url)
			if openBrowser {
				_ = openURL(url)
			}

			if err := w.Start(ctx); err != nil {
				return err
			}

			var showing sync.Mutex
			show := func() (protocol.CitySnapshot, bool) {
				showing.Lock()
				defer showing.Unlock()
				prev, err := citybuild.Load(active)
				if err != nil {
					return protocol.CitySnapshot{}, false
				}
				c, _, fm, err := citybuild.Rebuild(active, prev)
				if err != nil {
					return protocol.CitySnapshot{}, false
				}
				_ = citybuild.Write(active, c)
				snap := citybuild.Snapshot(c, fm)
				body, _ := json.Marshal(snap)
				_ = srv.Broadcast(protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: body})
				return snap, true
			}

			changed := func() {}
			if autoSync {
				auto := citysync.NewAuto(citysync.AutoOptions{Root: active, Sync: reloading(
					newAutoSyncer(cmd).sync(active, false, false), func() { show() })})
				syncing, cancel := context.WithCancel(ctx)
				synced := make(chan struct{})
				go func() {
					defer close(synced)
					auto.Run(syncing)
				}()
				defer func() {
					cancel()
					select {
					case <-synced:
					case <-time.After(syncStopWait):
					}
				}()
				changed = auto.Changed
			}

			go func() {
				for ev := range w.Events() {
					snap, ok := show()
					if !ok {
						continue
					}
					changed()
					if ev.Op == watcher.Modified || ev.Op == watcher.Created {
						// also emit building.updated for edited paths
						for _, b := range snap.Buildings {
							if b.Path == ev.Path || b.Path == ev.To() {
								payload, _ := json.Marshal(protocol.BuildingUpdated{
									BuildingID: b.ID, NewLoc: b.Loc, Language: b.Language, Tier: b.Tier,
								})
								_ = srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: payload})
							}
						}
					}
				}
			}()

			<-ctx.Done()
			return nil
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, "Listen port (default 4747, 0 = ephemeral)")
	cmd.Flags().StringVar(&host, "host", "", "Listen host")
	cmd.Flags().BoolVar(&openBrowser, "open", false, "Open browser")
	cmd.Flags().BoolVar(&all, "all", false, "Serve all discovered cities")
	cmd.Flags().BoolVar(&demo, "demo", false, "Open with demo recording mode")
	cmd.Flags().StringSliceVar(&roots, "roots", nil, "Roots for --all discovery")
	cmd.Flags().BoolVar(&standalone, "standalone", false, "Serve from here even when the daemon is running")
	cmd.Flags().BoolVar(&autoSync, "auto-sync", false, "Keep the city on the sync server up to date (needs login)")
	return cmd
}

func openURL(url string) error {
	// best-effort; never fail up because browser open failed
	return nil
}
