package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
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

// stopWait is how long a stopped service gets to let go of the daemon's lock.
var stopWait = 5 * time.Second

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

// handStarted reports the process id of a daemon that the service did not
// start, which the service can neither stop nor take over from.
func handStarted(ctx context.Context, m service.Manager) (int, bool) {
	status, err := m.Status(ctx)
	if err != nil || status.State == service.Running {
		return 0, false
	}
	dir, err := daemon.DefaultDir()
	if err != nil {
		return 0, false
	}
	state, running, err := daemon.Running(dir)
	return state.PID, err == nil && running
}

// stopService stops the service and waits for its daemon to be gone.
func stopService(ctx context.Context, m service.Manager) error {
	if err := m.Stop(ctx); err != nil {
		return err
	}
	dir, err := daemon.DefaultDir()
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(stopWait); ; time.Sleep(100 * time.Millisecond) {
		state, running, err := daemon.Running(dir)
		if err != nil || !running {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("a daemon started by hand is still running (pid %d): stop it where it runs", state.PID)
		}
	}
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
	if optedOut() {
		args = append(args, "--telemetry", "off")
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
			if pid, ok := handStarted(ctx, m); ok {
				return fmt.Errorf("a daemon started by hand is running (pid %d): stop it first", pid)
			}
			markServiceSetUp(ctx)
			return m.Install(ctx, spec)
		})
	control("disable", "Stop the daemon and remove it from login",
		"The daemon is removed and will not start at login.",
		func(ctx context.Context, m service.Manager) error {
			markServiceSetUp(ctx) // `init` must not bring it back
			return m.Uninstall(ctx)
		})
	control("start", "Start the installed daemon", "Daemon started.",
		func(ctx context.Context, m service.Manager) error { return m.Start(ctx) })
	control("stop", "Stop the daemon until the next start or login", "Daemon stopped.",
		stopService)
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
			if want, ok := unreachableByHooks(state.URL); err == nil && running && ok {
				_, err = fmt.Fprintf(stdout, "warning:  agent hooks post to port %d, which something else held when the\n"+
					"          daemon started. Close it and restart the daemon.\n", want)
			}
			return err
		},
	}
}

// unreachableByHooks returns the configured port when the daemon is serving
// somewhere else.
func unreachableByHooks(served string) (int, bool) {
	cfg, err := config.Load(mustConfigPath())
	if err != nil {
		return 0, false
	}
	address, err := url.Parse(served)
	if err != nil || address.Port() == "" || address.Port() == strconv.Itoa(cfg.Port) {
		return 0, false
	}
	return cfg.Port, true
}

// loopbackOnly keeps the daemon, which serves every project on this machine,
// off the network.
func loopbackOnly(ctx context.Context, host string) string {
	if ip := net.ParseIP(host); host == "" || host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return host
	}
	logging.FromContext(ctx).Warn("daemon.host_refused",
		zap.String("event", "daemon.host_refused"), zap.String("reason", "not a loopback address"))
	return "127.0.0.1"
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
	if errors.Is(err, service.ErrUnsupported) { // no user session to ask
		return "not supported on this system", nil
	}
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
				Registry: daemon.Open(dir), Host: loopbackOnly(ctx, cfg.Host), Port: port, Preferences: prefs,
				Discovery: daemon.DiscoveryOptions{Roots: cfg.ScanRoots, SkipPersonal: cfg.SkipPersonalRoots},
				Sync:      newAutoSyncer(cmd).forDaemon,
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
	if telemetryFlag != "" {
		args = append(args, "--telemetry", telemetryFlag)
	}
	// A crash is explained on standard error, which Task Scheduler discards.
	logs := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	crashes, err := os.OpenFile(filepath.Join(logs, "daemon.err.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- in the agentcity dir
	if err != nil {
		return fmt.Errorf("open crash log: %w", err)
	}
	defer func() { _ = crashes.Close() }()
	return keepAlive(ctx, func() *exec.Cmd {
		cmd := exec.Command(self, args...) // #nosec G204 -- this program
		cmd.Stderr = crashes
		return cmd
	}, restartDelay)
}
