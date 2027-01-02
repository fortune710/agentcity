package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/daemon/service"
	"github.com/fortune710/agentcity/internal/logging"
)

// serviceSetUpFile records that the background service was installed or removed
// on purpose, so that `init` does not install it again.
const serviceSetUpFile = "service-setup"

// registerCity adds a city to the daemon's registry. A failure only costs
// background tracking, so it is logged and the command carries on.
func registerCity(ctx context.Context, path, cityID string, source daemon.Source) {
	dir, err := daemon.DefaultDir()
	if err == nil {
		_, err = daemon.Open(dir).Register(path, cityID, source)
	}
	if err != nil {
		logging.FromContext(ctx).Warn("daemon.register_failed",
			zap.String("event", "daemon.register_failed"), zap.Error(err))
	}
}

// cityURL points the daemon's viewer at the city in path.
func cityURL(url, path string) string {
	dir, err := daemon.DefaultDir()
	if err != nil {
		return url
	}
	id, err := daemon.Open(dir).ViewID(path)
	if err != nil || id == "" {
		return url
	}
	return url + "?city=" + id
}

// daemonURL is where the running daemon serves, or "".
func daemonURL() string {
	dir, err := daemon.DefaultDir()
	if err != nil {
		return ""
	}
	state, running, err := daemon.Running(dir)
	if err != nil || !running {
		return ""
	}
	return state.URL
}

func daemonOptedOut() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AGENTCITY_DAEMON"))) {
	case "off", "false", "0", "no":
		return true
	}
	return false
}

func serviceSetUpBefore() bool {
	dir, err := daemon.DefaultDir()
	if err != nil {
		return true
	}
	_, err = os.Stat(filepath.Join(dir, serviceSetUpFile))
	return !errors.Is(err, os.ErrNotExist)
}

func markServiceSetUp(ctx context.Context) {
	dir, err := daemon.DefaultDir()
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, serviceSetUpFile), nil, 0o600)
	}
	if err != nil {
		logging.FromContext(ctx).Warn("daemon.setup_not_recorded",
			zap.String("event", "daemon.setup_not_recorded"), zap.Error(err))
	}
}

// setUpDaemonOnce installs the background service the first time a person at a
// terminal runs `init` from a release build.
func setUpDaemonOnce(ctx context.Context, out io.Writer) error {
	if version == "dev" || !terminal() || inCI() || daemonOptedOut() || serviceSetUpBefore() {
		return nil
	}
	manager, err := newServiceManager()
	var status service.Status
	if err == nil {
		status, err = manager.Status(ctx)
	}
	if err == nil && status.State == service.NotInstalled {
		var spec service.Spec
		if spec, err = serviceSpec(); err == nil {
			markServiceSetUp(ctx) // offered once, whatever happens next
			err = manager.Install(ctx, spec)
		}
		if err == nil {
			_, err = fmt.Fprint(out, "\nAgentCity now tracks your cities in the background and starts at login.\n"+
				"Run `agentcity daemon disable` to turn this off.\n")
			return err
		}
		if !errors.Is(err, service.ErrUnsupported) {
			if _, writeErr := fmt.Fprintf(out, "\nThe background daemon could not be started: %v\n"+
				"Run `agentcity daemon enable` to try again.\n", err); writeErr != nil {
				return writeErr
			}
		}
	}
	if err != nil && !errors.Is(err, service.ErrUnsupported) {
		logging.FromContext(ctx).Warn("daemon.setup_failed",
			zap.String("event", "daemon.setup_failed"), zap.Error(err))
	}
	return nil
}
