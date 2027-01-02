package citysync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/filelock"
	"github.com/fortune710/agentcity/internal/pathutil"
)

const (
	// lockWait is how often a sync looks whether the one before it has finished.
	lockWait       = 100 * time.Millisecond
	maxRecordBytes = 4 << 10
)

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

// record says that this machine's user shared a folder. It is kept in the state
// directory, as a downloaded project can bring its own city.json and notes.
type record struct {
	Server string `json:"server"`
	CityID string `json:"cityId"`
}

// Synced reports whether the folder at root has been synced from this machine
// to server, as the city its city.json names.
func Synced(stateDir, root, server string) bool {
	key, err := folderKey(root)
	if err != nil || stateDir == "" {
		return false
	}
	raw, err := pathutil.ReadRegular(filepath.Join(stateDir, "sync", key+".json"), maxRecordBytes)
	var r record
	if err != nil || json.Unmarshal(raw, &r) != nil {
		return false
	}
	c, err := citybuild.Load(root)
	return err == nil && r.Server == server && r.CityID != "" && r.CityID == c.CityID
}

func saveRecord(stateDir, root string, r record) error {
	key, err := folderKey(root)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	dir := filepath.Join(stateDir, "sync")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return pathutil.WriteFileAtomic(filepath.Join(dir, key+".json"), raw, 0o600)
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
