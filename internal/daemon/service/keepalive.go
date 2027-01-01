package service

import (
	"context"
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
	for ctx.Err() == nil {
		cmd := program()
		release, err := startBound(cmd)
		if err != nil {
			return fmt.Errorf("start %s: %w", cmd.Path, err)
		}
		started := time.Now()
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			<-exited
			release()
			return nil
		case err = <-exited:
			release()
		}
		if err == nil {
			return nil
		}
		if time.Since(started) >= stableRun {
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
