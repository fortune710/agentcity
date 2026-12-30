package watcher

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestOpString(t *testing.T) {
	assert.Equal(t, "created", Created.String())
	assert.Equal(t, "modified", Modified.String())
	assert.Equal(t, "deleted", Deleted.String())
	assert.Equal(t, "moved", Moved.String())
	assert.Equal(t, "unknown", Op(99).String())
}

func TestMarkStale(t *testing.T) {
	edit := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	assert.True(t, MarkStale(edit, time.Time{}))
	assert.True(t, MarkStale(edit, edit.Add(-time.Second)))
	assert.False(t, MarkStale(edit, edit))
	assert.False(t, MarkStale(edit, edit.Add(time.Second)))
}

func TestEventPaths(t *testing.T) {
	moved := Event{Op: Moved, Path: "b/new.go", OldPath: "a/old.go"}
	assert.Equal(t, "a/old.go", moved.From())
	assert.Equal(t, "b/new.go", moved.To())

	created := Event{Op: Created, Path: "main.go"}
	assert.Equal(t, "main.go", created.From())
	assert.Equal(t, "main.go", created.To())
}
