package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHintMoveEmitsMovedEvent(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600))
	w, err := New(Options{Root: root, Debounce: time.Millisecond})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { _ = w.Close() })

	w.HintMove("old/x.go", "new/x.go")

	select {
	case ev := <-w.Events():
		assert.Equal(t, Moved, ev.Op)
		assert.Equal(t, "new/x.go", ev.Path)
		assert.Equal(t, "old/x.go", ev.OldPath)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for move hint")
	}
}
