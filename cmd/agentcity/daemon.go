package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/daemon/service"
	"github.com/fortune710/agentcity/internal/localserver"
	"github.com/fortune710/agentcity/internal/logging"
)

// noPrompt marks commands that a service runs, where nobody can answer the
// first-run telemetry question.
const noPrompt = "agentcity:no-prompt"

const restartDelay = 5 * time.Second

// Tests replace these so that nothing is installed or spawned.
var (
	newServiceManager = func() (service.Manager, error) { return service.New(service.Options{}) }
	keepAlive         = service.KeepAlive
)

// daemonDir is the folder that holds the registry and the daemon's files.
func daemonDir(home string) (string, error) {
	if home != "" {
		return filepath.Abs(home)
	}
	return daemon.DefaultDir()
}

// serviceSpec describes the background service that runs this program.
func serviceSpec() (service.Spec, error) {
	self, err := os.Executable()
	if err != nil {
		return service.Spec{}, fmt.Errorf("find this program: %w", err)
	}
	dir, err := daemon.DefaultDir()
	if err != nil {
		return service.Spec{}, err
	}
	args := []string{"daemon", "run"}
	// A service does not inherit this shell's environment.
	if os.Getenv("AGENTCITY_HOME") != "" {
		args = append(args, "--home", dir)
	}
	// Task Scheduler does not restart a crashed program.
	if runtime.GOOS == "windows" {
		args = append(args, "--keep-alive")
	}
	return service.Spec{
		Executable: self, Args: args,
		LogDir: filepath.Join(dir, "logs"), SearchPath: os.Getenv("PATH"),
	}, nil
}

func newDaemonCmd(stdout io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Manage the background daemon that tracks every city",
		Args:  cobra.NoArgs,
	}
	control := func(use, short, done string, act func(context.Context, service.Manager) error) {
		cmd.AddCommand(&cobra.Command{
			Use: use, Short: short, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				manager, err := newServiceManager()
				if err == nil {
					err = act(cmd.Context(), manager)
				}
				if errors.Is(err, service.ErrNotInstalled) {
					return fmt.Errorf("%w: run `agentcity daemon enable` first", err)
				}
				if err != nil {
					return fmt.Errorf("daemon %s: %w", use, err)
				}
				_, err = fmt.Fprintln(stdout, done)
				return err
			},
		})
	}
	control("enable", "Run the daemon now and at every login",
		"The daemon runs in the background and starts at login.",
		func(ctx context.Context, m service.Manager) error {
			spec, err := serviceSpec()
			if err != nil {
				return err
			}
			return m.Install(ctx, spec)
		})
	control("disable", "Stop the daemon and remove it from login",
		"The daemon is removed and will not start at login.",
		func(ctx context.Context, m service.Manager) error { return m.Uninstall(ctx) })
	control("start", "Start the installed daemon", "Daemon started.",
		func(ctx context.Context, m service.Manager) error { return m.Start(ctx) })
	control("stop", "Stop the daemon until the next start or login", "Daemon stopped.",
		func(ctx context.Context, m service.Manager) error { return m.Stop(ctx) })
	cmd.AddCommand(newDaemonStatusCmd(stdout), newDaemonRunCmd())
	return cmd
}

func newDaemonStatusCmd(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the background service and the running daemon",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			described, err := describeService(cmd.Context())
			if err != nil {
				return fmt.Errorf("daemon status: %w", err)
			}
			dir, err := daemon.DefaultDir()
			if err != nil {
				return err
			}
			state, running, err := daemon.Running(dir)
			if err != nil {
				return fmt.Errorf("daemon status: %w", err)
			}
			process := "not running"
			if running {
				process = fmt.Sprintf("%s (pid %d, since %s)",
					state.URL, state.PID, state.StartedAt.Local().Format(time.DateTime))
			}
			cities, err := daemon.Open(dir).List()
			if err != nil {
				return fmt.Errorf("daemon status: %w", err)
			}
			_, err = fmt.Fprintf(stdout, "service:  %s\ndaemon:   %s\ncities:   %d\n", described, process, len(cities))
			return err
		},
	}
}

func describeService(ctx context.Context) (string, error) {
	manager, err := newServiceManager()
	if errors.Is(err, service.ErrUnsupported) {
		return "not supported on this system", nil
	}
	if err != nil {
		return "", err
	}
	status, err := manager.Status(ctx)
	if err != nil {
		return "", err
	}
	if status.State == service.NotInstalled {
		return "not installed (run `agentcity daemon enable`)", nil
	}
	login := "does not start at login"
	if status.Enabled {
		login = "starts at login"
	}
	return fmt.Sprintf("%s, %s\n          %s", status.State, login, status.Definition), nil
}

func newDaemonRunCmd() *cobra.Command {
	var home string
	var port int
	var restart bool
	cmd := &cobra.Command{
		Use:         "run",
		Short:       "Run the daemon in the foreground (what the service runs)",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{noPrompt: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			dir, err := daemonDir(home)
			if err != nil {
				return err
			}
			if restart {
				return runKeptAlive(ctx, dir, port)
			}
			cfg, err := config.Load(mustConfigPath())
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("port") {
				port = cfg.Port
			}
			prefs, invalid := localserver.Preferences(cfg.Visual).Normalized()
			if len(invalid) > 0 {
				logging.FromContext(ctx).Warn("preferences.invalid",
					zap.String("event", "preferences.invalid"), zap.Strings("fields", invalid))
			}
			return daemon.Run(ctx, daemon.SupervisorOptions{
				Registry: daemon.Open(dir), Host: cfg.Host, Port: port, Preferences: prefs,
				Discovery: daemon.DiscoveryOptions{Roots: cfg.ScanRoots, SkipPersonal: cfg.SkipPersonalRoots},
			})
		},
	}
	cmd.Flags().StringVar(&home, "home", "", "Folder of the registry (default ~/.agentcity)")
	cmd.Flags().IntVar(&port, "port", 0, "Listen port (default from config)")
	cmd.Flags().BoolVar(&restart, "keep-alive", false, "Restart the daemon if it crashes")
	return cmd
}

// runKeptAlive runs `daemon run` as a child and restarts it after a crash.
func runKeptAlive(ctx context.Context, dir string, port int) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find this program: %w", err)
	}
	args := []string{"daemon", "run", "--home", dir}
	if port != 0 {
		args = append(args, "--port", fmt.Sprint(port))
	}
	return keepAlive(ctx, func() *exec.Cmd {
		return exec.Command(self, args...) // #nosec G204 -- this program
	}, restartDelay)
}
