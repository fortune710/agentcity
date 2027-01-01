// Command server is the AgentCity sync server.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/server"
)

// version is set by the release build.
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run serves until ctx ends and returns the exit code. With --healthcheck it
// only asks the running server whether it is healthy.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, "server:", err)
		return 1
	}
	if len(args) == 1 && args[0] == "--healthcheck" {
		port, err := server.Port(getenv)
		if err == nil {
			err = server.Healthcheck(ctx, port)
		}
		if err != nil {
			return fail(err)
		}
		return 0
	}
	cfg, err := server.LoadConfig(getenv)
	if err != nil {
		return fail(err)
	}
	// The server always ships its logs when it has a token.
	logger, err := logging.Init(logging.Options{
		Service: "agentcity-server", Output: stdout, CLIVersion: version, Level: cfg.LogLevel,
		ShipToPostHog: true, PostHogToken: cfg.PostHogToken, PostHogHost: cfg.PostHogHost,
	})
	if err != nil {
		return fail(err)
	}
	defer func() {
		flushing, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = logger.Shutdown(flushing)
	}()
	if err := server.Run(ctx, cfg, logger.Logger); err != nil {
		logger.Logger.Error("server.failed", zap.String("event", "server.failed"), zap.Error(err))
		return 1
	}
	return 0
}
