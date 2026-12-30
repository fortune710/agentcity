package watcher

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultDebounceInRange(t *testing.T) {
	assert.GreaterOrEqual(t, DefaultDebounce, 75*time.Millisecond)
	assert.LessOrEqual(t, DefaultDebounce, 150*time.Millisecond)
}

func TestDebounceCollapsesBurstWrites(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	d := NewDebouncer(100*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})

	d.Push(Event{Op: Modified, Path: "a.go"})
	clock.Advance(40 * time.Millisecond)
	d.Push(Event{Op: Modified, Path: "a.go"})
	clock.Advance(40 * time.Millisecond)
	d.Push(Event{Op: Modified, Path: "a.go"})
	assert.Empty(t, got)

	clock.Advance(99 * time.Millisecond)
	assert.Empty(t, got)

	clock.Advance(1 * time.Millisecond)
	require.Len(t, got, 1)
	assert.Equal(t, Modified, got[0].Op)
	assert.Equal(t, "a.go", got[0].Path)
}

func TestDebounceSeparatesQuietWrites(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	d := NewDebouncer(100*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})

	d.Push(Event{Op: Modified, Path: "a.go"})
	clock.Advance(100 * time.Millisecond)
	require.Len(t, got, 1)

	d.Push(Event{Op: Modified, Path: "a.go"})
	clock.Advance(100 * time.Millisecond)
	require.Len(t, got, 2)
}

func TestDebounceIndependentPaths(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	d := NewDebouncer(100*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})

	d.Push(Event{Op: Modified, Path: "a.go"})
	d.Push(Event{Op: Modified, Path: "b.go"})
	clock.Advance(100 * time.Millisecond)
	require.Len(t, got, 2)
	paths := []string{got[0].Path, got[1].Path}
	assert.ElementsMatch(t, []string{"a.go", "b.go"}, paths)
}

func TestDebounceCreateThenWriteCollapsesToCreated(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	d := NewDebouncer(100*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})

	d.Push(Event{Op: Created, Path: "new.go"})
	clock.Advance(20 * time.Millisecond)
	d.Push(Event{Op: Modified, Path: "new.go"})
	clock.Advance(100 * time.Millisecond)
	require.Len(t, got, 1)
	assert.Equal(t, Created, got[0].Op)
}

func TestAtomicSaveCollapsesToSingleModified(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	d := NewDebouncer(100*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})

	// Vim/VS Code/Cursor: write temp, rename over target.
	d.Push(Event{Op: Created, Path: "main.go.tmp"})
	clock.Advance(10 * time.Millisecond)
	d.Push(Event{Op: Renamed, Path: "main.go"})
	clock.Advance(10 * time.Millisecond)
	d.Push(Event{Op: Created, Path: "main.go"})
	clock.Advance(10 * time.Millisecond)
	d.Push(Event{Op: Modified, Path: "main.go"})
	assert.Empty(t, got)

	clock.Advance(100 * time.Millisecond)
	require.Len(t, got, 1)
	assert.Equal(t, Modified, got[0].Op)
	assert.Equal(t, "main.go", got[0].Path)
}

func TestDebounceClampsOutOfRangeDelay(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	low := NewDebouncer(10*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})
	low.Push(Event{Op: Modified, Path: "a.go"})
	clock.Advance(74 * time.Millisecond)
	assert.Empty(t, got)
	clock.Advance(1 * time.Millisecond)
	require.Len(t, got, 1)

	got = nil
	high := NewDebouncer(time.Second, clock, func(ev Event) {
		got = append(got, ev)
	})
	high.Push(Event{Op: Modified, Path: "b.go"})
	clock.Advance(150 * time.Millisecond)
	require.Len(t, got, 1)
}

func TestDebounceFlushOnClose(t *testing.T) {
	clock := NewFakeClock(time.Unix(0, 0))
	var got []Event
	d := NewDebouncer(100*time.Millisecond, clock, func(ev Event) {
		got = append(got, ev)
	})
	d.Push(Event{Op: Modified, Path: "a.go"})
	d.Flush()
	require.Len(t, got, 1)
	assert.Equal(t, "a.go", got[0].Path)
}
