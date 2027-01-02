package citysync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/fortune710/agentcity/internal/pathutil"
)

const (
	queueName     = "sync-queue.json"
	maxQueueBytes = 64 << 10
)

// Pending is what the server has not had yet. A sync sends the difference from
// what it last took, so any number of changes go up as one.
type Pending struct {
	Since     time.Time `json:"since"`
	Changes   int       `json:"changes"` // how many changes that one sync will carry
	Attempts  int       `json:"attempts"`
	LastError string    `json:"lastError,omitempty"`
}

// Queue keeps Pending across restarts, in the city's folder.
type Queue struct{ path string }

// OpenQueue returns the queue of the city in root.
func OpenQueue(root string) Queue {
	return Queue{path: filepath.Join(root, ".agentcity", queueName)}
}

// Load returns what is pending, if anything is. A file it cannot read counts
// as nothing: the next sync compares everything anyway.
func (q Queue) Load() (Pending, bool) {
	var p Pending
	raw, err := pathutil.ReadRegular(q.path, maxQueueBytes)
	if err != nil || json.Unmarshal(raw, &p) != nil {
		return Pending{}, false
	}
	p.Attempts, p.Changes = max(p.Attempts, 0), max(p.Changes, 0)
	return p, true
}

func (q Queue) save(p Pending) error {
	raw, err := json.Marshal(p)
	if err == nil {
		err = pathutil.WriteFileAtomic(q.path, raw, 0o600)
	}
	if err != nil {
		return fmt.Errorf("save the sync queue: %w", err)
	}
	return nil
}

// Clear forgets what was pending.
func (q Queue) Clear() error {
	if err := os.Remove(q.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear the sync queue: %w", err)
	}
	return nil
}
