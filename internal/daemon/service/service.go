// Package service installs the daemon as a per-user background service.
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Spec says what the service runs.
type Spec struct {
	Executable string
	Args       []string
	LogDir     string // where launchd writes crash output; systemd keeps it in the journal
	SearchPath string // PATH for the service, so that it finds git
}

// State is what the service is doing.
type State string

// Service states.
const (
	NotInstalled State = "not installed"
	Stopped      State = "stopped"
	Running      State = "running"
)

// Status describes the installed service.
type Status struct {
	State      State
	Enabled    bool   // starts at login
	Definition string // file or task that holds the definition
}

// Manager controls the per-user service. Install also enables it at login and
// (re)starts it.
type Manager interface {
	Install(ctx context.Context, spec Spec) error
	Uninstall(ctx context.Context) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Status(ctx context.Context) (Status, error)
}

// Stopping is asynchronous on launchd and Task Scheduler, and a process gets
// about 20 s to exit.
var (
	exitPoll    = 200 * time.Millisecond
	exitTimeout = 25 * time.Second
)

// Runner runs an OS tool and returns its combined output.
type Runner func(ctx context.Context, name string, args ...string) (string, error)

// Options selects and configures a Manager. Zero values use the current user
// and operating system.
type Options struct {
	GOOS string
	Home string
	UID  int
	User string // Windows account, as DOMAIN\name
	Run  Runner
}

var (
	// ErrUnsupported reports a system without a per-user service manager.
	ErrUnsupported = errors.New("background service is not supported here")
	// ErrNotInstalled reports that Install has not run.
	ErrNotInstalled = errors.New("background service is not installed")
)

// New returns the Manager for the operating system.
func New(opts Options) (Manager, error) {
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.UID == 0 {
		opts.UID = os.Getuid()
	}
	if opts.Run == nil {
		opts.Run = execRunner
	}
	if opts.Home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve home dir: %w", err)
		}
		opts.Home = home
	}
	switch opts.GOOS {
	case "darwin":
		return &launchd{home: opts.Home, uid: opts.UID, run: opts.Run}, nil
	case "linux":
		return &systemd{home: opts.Home, run: opts.Run}, nil
	case "windows":
		if opts.User == "" {
			current, err := user.Current()
			if err != nil {
				return nil, fmt.Errorf("resolve current user: %w", err)
			}
			opts.User = current.Username
		}
		return &taskScheduler{user: opts.User, name: windowsTaskName(opts.User), run: opts.Run}, nil
	default:
		return nil, fmt.Errorf("%s: %w", opts.GOOS, ErrUnsupported)
	}
}

func execRunner(ctx context.Context, name string, args ...string) (string, error) {
	// #nosec G204 -- fixed OS tools with arguments built by this package
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s",
			name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// installed reports whether the definition file exists.
func installed(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	return true, nil
}

func requireInstalled(path string) error {
	ok, err := installed(path)
	if err == nil && !ok {
		return ErrNotInstalled
	}
	return err
}

func writeDefinition(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create service dir: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write service definition: %w", err)
	}
	return nil
}

func removeDefinition(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove service definition: %w", err)
	}
	return nil
}

// checkSpec refuses control characters, which would add lines to a definition.
func checkSpec(spec Spec) error {
	values := append([]string{spec.Executable, spec.LogDir, spec.SearchPath}, spec.Args...)
	for _, v := range values {
		if strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
			return fmt.Errorf("service definition value %q has a control character", v)
		}
	}
	return nil
}
