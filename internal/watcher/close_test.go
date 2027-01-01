package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A timer can be delivering an event at the moment the watcher is closed.
func TestCloseWhileAnEventIsBeingDelivered(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600))
	w, err := New(Options{Root: root, OnStale: func(string, time.Time) {
		close(entered)
		<-release
	}})
	require.NoError(t, err)
	require.NoError(t, w.Start(context.Background()))

	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		w.dispatch(Event{Op: Modified, Path: "a.go"})
	}()
	<-entered
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		require.NoError(t, w.Close())
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)

	for _, done := range []chan struct{}{delivered, closed} {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("stuck")
		}
	}
	w.HintMove("a.go", "b.go") // late hints and events are dropped
	w.onStale = nil
	w.dispatch(Event{Op: Modified, Path: "a.go"})
}
