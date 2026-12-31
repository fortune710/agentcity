package watcher

import "time"

// Op is a normalized file-change operation.
type Op int

const (
	// Created is a newly appeared file.
	Created Op = iota
	// Modified is an in-place content change.
	Modified
	// Deleted is a removed file.
	Deleted
	// Moved is a rename or cross-folder move.
	Moved
	// Renamed is a raw fsnotify rename held for pairing.
	Renamed
)

// String returns a stable lowercase name for the operation.
func (o Op) String() string {
	switch o {
	case Created:
		return "created"
	case Modified:
		return "modified"
	case Deleted:
		return "deleted"
	case Moved:
		return "moved"
	case Renamed:
		return "renamed"
	default:
		return "unknown"
	}
}

// Event is a normalized internal file-change event.
type Event struct {
	Op      Op
	Path    string
	OldPath string
	Hash    string
	Inode   uint64
}

// From returns the source path of the event.
func (e Event) From() string {
	if e.Op == Moved && e.OldPath != "" {
		return e.OldPath
	}
	return e.Path
}

// To returns the destination path of the event.
func (e Event) To() string {
	return e.Path
}

// StaleHook is invoked when a watched file is edited.
type StaleHook func(path string, editTime time.Time)

// MarkStale reports whether an edit should set staleSinceEdit.
func MarkStale(editTime, lastRunAt time.Time) bool {
	if lastRunAt.IsZero() {
		return true
	}
	return editTime.After(lastRunAt)
}
