package service

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

const (
	maxRestartDelay = time.Minute
	// A program that ran this long had recovered, so the next wait is short again.
	stableRun = time.Minute
)

// KeepAlive runs a program until it exits cleanly or ctx ends, starting it
// again after a crash. Task Scheduler does not do that, so on Windows the
// service runs the daemon through this; if this process is ended, the program
// goes with it.
func KeepAlive(ctx context.Context, program func() *exec.Cmd, delay time.Duration) error {
	leaveConsole()
	wait := delay
	ran := false
	for ctx.Err() == nil {
		started := time.Now()
		err := runBound(ctx, program())
		var failed *startError
		switch {
		case ctx.Err() != nil || err == nil:
			return nil
		case errors.As(err, &failed) && !ran:
			return err // nothing will change: it never started
		case !errors.As(err, &failed):
			ran = true
		}
		if failed == nil && time.Since(started) >= stableRun {
			wait = delay
		}
		logging.FromContext(ctx).Warn("daemon.crashed",
			zap.String("event", "daemon.crashed"), zap.Duration("restart_in", wait), zap.Error(err))
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(2*wait, maxRestartDelay)
	}
	return nil
}

// startError reports a program that could not be started at all.
type startError struct {
	path string
	err  error
}

func (e *startError) Error() string { return fmt.Sprintf("start %s: %v", e.path, e.err) }

func (e *startError) Unwrap() error { return e.err }

// runBound runs cmd to its end, or kills it when ctx ends.
func runBound(ctx context.Context, cmd *exec.Cmd) error {
	release, err := startBound(cmd)
	if err != nil {
		return &startError{path: cmd.Path, err: err}
	}
	defer release()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-exited
		return nil
	case err = <-exited:
		return err
	}
}
