//go:build !windows

package filelock

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Exclusive takes an exclusive advisory lock that the OS drops if the process
// dies. With wait false it returns ErrLocked when another process holds it.
func Exclusive(path string, wait bool) (func(), error) {
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	return flock(path, how)
}

// Shared is for checking whether the exclusive lock is held: checks do not
// get in each other's way. It returns ErrLocked when it is.
func Shared(path string) (func(), error) {
	return flock(path, syscall.LOCK_SH|syscall.LOCK_NB)
}

func flock(path string, how int) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- path under the agentcity dir
	if err != nil {
		return nil, fmt.Errorf("open lock: %w", err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), how) // #nosec G115 -- file descriptors fit in int
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("flock: %w", err)
	}
	return func() { _ = f.Close() }, nil
}
