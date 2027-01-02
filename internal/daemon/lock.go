package daemon

import "github.com/fortune710/agentcity/internal/filelock"

// ErrLocked reports that another process holds the lock.
var ErrLocked = filelock.ErrLocked

var lockFile, lockShared = filelock.Exclusive, filelock.Shared
