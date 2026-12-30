package watcher

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoveWindowDefault(t *testing.T) {
	assert.Equal(t, 500*time.Millisecond, DefaultMoveWindow)
}

func TestRenameCreatePairByHash(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "old.go", Hash: "abc", Inode: 7})
	clock.Advance(100 * time.Millisecond)
	m.Push(Event{Op: Created, Path: "new.go", Hash: "abc", Inode: 7})
	require.Len(t, got, 1)
	assert.Equal(t, Moved, got[0].Op)
	assert.Equal(t, "old.go", got[0].OldPath)
	assert.Equal(t, "new.go", got[0].Path)
	assert.Equal(t, "abc", got[0].Hash)

	clock.Advance(500 * time.Millisecond)
	require.Len(t, got, 1)
}

func TestCreateBeforeRenameStillPairs(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Created, Path: "dst/file.go", Hash: "same"})
	clock.Advance(50 * time.Millisecond)
	assert.Empty(t, got)
	m.Push(Event{Op: Renamed, Path: "src/file.go", Hash: "same"})
	require.Len(t, got, 1)
	assert.Equal(t, Moved, got[0].Op)
	assert.Equal(t, "src/file.go", got[0].OldPath)
	assert.Equal(t, "dst/file.go", got[0].Path)
}

func TestPairByInodeWhenHashMissing(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "a.go", Inode: 42})
	m.Push(Event{Op: Created, Path: "b.go", Inode: 42})
	require.Len(t, got, 1)
	assert.Equal(t, Moved, got[0].Op)
	assert.Equal(t, "a.go", got[0].OldPath)
	assert.Equal(t, "b.go", got[0].Path)
}

func TestUnpairedRenameBecomesDeleted(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "gone.go", Hash: "zzz"})
	clock.Advance(499 * time.Millisecond)
	assert.Empty(t, got)
	clock.Advance(1 * time.Millisecond)
	require.Len(t, got, 1)
	assert.Equal(t, Deleted, got[0].Op)
	assert.Equal(t, "gone.go", got[0].Path)
}

func TestUnpairedCreateBecomesCreated(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Created, Path: "fresh.go", Hash: "new"})
	clock.Advance(499 * time.Millisecond)
	assert.Empty(t, got)
	clock.Advance(1 * time.Millisecond)
	require.Len(t, got, 1)
	assert.Equal(t, Created, got[0].Op)
	assert.Equal(t, "fresh.go", got[0].Path)
}

func TestMismatchedHashDoesNotPair(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "old.go", Hash: "aaa", Inode: 1})
	m.Push(Event{Op: Created, Path: "new.go", Hash: "bbb", Inode: 2})
	assert.Empty(t, got)

	clock.Advance(500 * time.Millisecond)
	require.Len(t, got, 2)
	ops := []Op{got[0].Op, got[1].Op}
	assert.ElementsMatch(t, []Op{Deleted, Created}, ops)
}

func TestSamePathRenameCreateIsAtomicSave(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "main.go", Hash: "v1"})
	m.Push(Event{Op: Created, Path: "main.go", Hash: "v2"})
	require.Len(t, got, 1)
	assert.Equal(t, Modified, got[0].Op)
	assert.Equal(t, "main.go", got[0].Path)
}

func TestPassthroughModifiedAndDeleted(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Modified, Path: "edit.go"})
	m.Push(Event{Op: Deleted, Path: "drop.go"})
	require.Len(t, got, 2)
	assert.Equal(t, Modified, got[0].Op)
	assert.Equal(t, Deleted, got[1].Op)
}

func TestMoveBufferFlushEmitsPending(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})
	m.Push(Event{Op: Renamed, Path: "old.go", Hash: "h"})
	m.Push(Event{Op: Created, Path: "other.go", Hash: "x"})
	m.Flush()
	require.Len(t, got, 2)
}

func TestRenameCreatePairWhenRenameMetaMissingSoleCandidate(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	// Rename lost hash/inode (lookup miss); sole pending create should still pair.
	m.Push(Event{Op: Renamed, Path: "pkg/inner/renamed.go"})
	clock.Advance(20 * time.Millisecond)
	m.Push(Event{Op: Created, Path: "other/renamed.go", Hash: "xyz", Inode: 99})
	require.Len(t, got, 1)
	assert.Equal(t, Moved, got[0].Op)
	assert.Equal(t, "pkg/inner/renamed.go", got[0].OldPath)
	assert.Equal(t, "other/renamed.go", got[0].Path)
	assert.Equal(t, "xyz", got[0].Hash)
	assert.Equal(t, uint64(99), got[0].Inode)
}

func TestRenameCreateDoNotPairAmbiguousWithoutMeta(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "a.go"})
	m.Push(Event{Op: Renamed, Path: "b.go"})
	m.Push(Event{Op: Created, Path: "c.go", Hash: "1"})
	assert.Empty(t, got)
	clock.Advance(DefaultMoveWindow)
	require.Len(t, got, 3) // two deletes + one create
}

func TestRenameCreatePairByInodeWhenCreateHashDeferred(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	m := NewMoveBuffer(DefaultMoveWindow, clock, func(ev Event) {
		got = append(got, ev)
	})

	m.Push(Event{Op: Renamed, Path: "old.go", Hash: "abc", Inode: 42})
	clock.Advance(50 * time.Millisecond)
	// Create arrives with inode only (hash still computing).
	m.Push(Event{Op: Created, Path: "new.go", Inode: 42})
	require.Len(t, got, 1)
	assert.Equal(t, Moved, got[0].Op)
	assert.Equal(t, "old.go", got[0].OldPath)
	assert.Equal(t, "new.go", got[0].Path)
	assert.Equal(t, uint64(42), got[0].Inode)
}
