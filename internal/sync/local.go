package citysync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fortune710/agentcity/internal/filelock"
	"github.com/fortune710/agentcity/internal/pathutil"
)

// lockWait is how often a sync looks whether the one before it has finished.
const lockWait = 100 * time.Millisecond

// folderKey names root in the state directory, however its path is spelled.
func folderKey(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", root, err)
	}
	abs = pathutil.Resolve(abs)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		abs = strings.ToLower(abs) // their filesystems usually ignore letter case
	}
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:16]), nil
}

// lockFolder waits until no other program is syncing the folder at root. The
// lock is kept in stateDir, where a downloaded project cannot plant it.
func lockFolder(ctx context.Context, stateDir, root string) (func(), error) {
	key, err := folderKey(root)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(stateDir, "sync")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("lock the folder: %w", err)
	}
	for {
		unlock, err := filelock.Exclusive(filepath.Join(dir, key+".lock"), false)
		if !errors.Is(err, filelock.ErrLocked) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(lockWait):
		}
	}
}
