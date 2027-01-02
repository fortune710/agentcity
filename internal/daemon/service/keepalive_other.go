//go:build !windows

package service

import "os/exec"

// launchd and systemd restart the daemon and clean up its processes themselves,
// so there is nothing to bind or detach here.
func startBound(cmd *exec.Cmd) (func(), error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {}, nil
}

func leaveConsole() {}
