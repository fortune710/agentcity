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

func TestWatcherRecursiveCreateEditRenameMoveDelete(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "pkg", "inner")
	movedDir := filepath.Join(root, "other")
	// Pre-create destination dirs so recursive watches exist before renames
	// (avoids a Create race under -race / busy CI runners).
	require.NoError(t, os.MkdirAll(nested, 0o750))
	require.NoError(t, os.MkdirAll(movedDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "seed.go"), []byte("package seed\n"), 0o600))

	w, err := New(Options{
		Root:       root,
		Debounce:   MinDebounce,
		MoveWindow: 10 * time.Second,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { _ = w.Close() })

	time.Sleep(200 * time.Millisecond)

	created := filepath.Join(nested, "hello.go")
	require.NoError(t, os.WriteFile(created, []byte("package inner\n"), 0o600))
	waitFor(t, w, func(ev Event) bool {
		return ev.Op == Created && ev.Path == "pkg/inner/hello.go"
	})

	require.NoError(t, os.WriteFile(created, []byte("package inner\n// edit\n"), 0o600))
	waitFor(t, w, func(ev Event) bool {
		return ev.Op == Modified && ev.Path == "pkg/inner/hello.go"
	})

	renamed := filepath.Join(nested, "renamed.go")
	require.NoError(t, os.Rename(created, renamed))
	waitForMove(t, w, "pkg/inner/hello.go", "pkg/inner/renamed.go")

	moved := filepath.Join(movedDir, "renamed.go")
	require.NoError(t, os.Rename(renamed, moved))
	waitForMove(t, w, "pkg/inner/renamed.go", "other/renamed.go")

	require.NoError(t, os.Remove(moved))
	waitFor(t, w, func(ev Event) bool {
		return ev.Op == Deleted && ev.Path == "other/renamed.go"
	})
}

func TestWatcherIgnoresRulesAndBinaries(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte("ignored/\n*.log\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".agentcityignore"), []byte("secret/\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "ignored"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "secret"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "node_modules", "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "keep.go"), []byte("package keep\n"), 0o600))

	w, err := New(Options{Root: root})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { _ = w.Close() })
	time.Sleep(50 * time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(root, "ignored", "skip.go"), []byte("package skip\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "secret", "token.go"), []byte("package secret\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "node_modules", "pkg", "index.js"), []byte("export {}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes.log"), []byte("log\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "logo.png"), []byte("\x89PNG\r\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "nul.go"), []byte("a\x00b"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "keep.go"), []byte("package keep\n// changed\n"), 0o600))

	waitFor(t, w, func(ev Event) bool {
		return ev.Op == Modified && ev.Path == "keep.go"
	})

	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		select {
		case ev := <-w.Events():
			assert.NotContains(t, ev.Path, "ignored/")
			assert.NotContains(t, ev.Path, "secret/")
			assert.NotContains(t, ev.Path, "node_modules/")
			assert.NotEqual(t, "notes.log", ev.Path)
			assert.NotEqual(t, "logo.png", ev.Path)
			assert.NotEqual(t, "nul.go", ev.Path)
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestWatcherAtomicSaveEmitsModified(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "main.go")
	require.NoError(t, os.WriteFile(target, []byte("package main\n"), 0o600))

	w, err := New(Options{Root: root})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { _ = w.Close() })
	time.Sleep(50 * time.Millisecond)

	tmp := filepath.Join(root, "main.go.tmp")
	require.NoError(t, os.WriteFile(tmp, []byte("package main\n// saved\n"), 0o600))
	require.NoError(t, os.Rename(tmp, target))

	waitFor(t, w, func(ev Event) bool {
		return (ev.Op == Modified || ev.Op == Created) && ev.Path == "main.go"
	})
}

func TestWatcherShutdownClosesEvents(t *testing.T) {
	root := t.TempDir()
	w, err := New(Options{Root: root})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, w.Start(ctx))
	cancel()
	require.NoError(t, w.Close())

	select {
	case _, ok := <-w.Events():
		assert.False(t, ok)
	case <-time.After(2 * time.Second):
		t.Fatal("events channel was not closed")
	}
}

func TestWatcherStaleHookOnEdit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "app.go")
	require.NoError(t, os.WriteFile(path, []byte("package app\n"), 0o600))

	var stalePath string
	w, err := New(Options{
		Root: root,
		OnStale: func(p string, _ time.Time) {
			stalePath = p
		},
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { _ = w.Close() })
	time.Sleep(50 * time.Millisecond)

	require.NoError(t, os.WriteFile(path, []byte("package app\n// edit\n"), 0o600))
	waitFor(t, w, func(ev Event) bool {
		return ev.Op == Modified && ev.Path == "app.go"
	})
	assert.Equal(t, "app.go", stalePath)
}

func waitFor(t *testing.T, w *Watcher, match func(Event) bool) {
	t.Helper()
	deadline := time.After(20 * time.Second)
	var seen []Event
	for {
		select {
		case ev, ok := <-w.Events():
			require.True(t, ok, "events closed while waiting")
			if match(ev) {
				return
			}
			seen = append(seen, ev)
		case <-deadline:
			t.Fatalf("timed out waiting for watcher event; seen=%v", seen)
		}
	}
}

// waitForMove accepts a paired Moved event, or Deleted+Created with matching inode
// (MoveBuffer may emit the latter if fsnotify Create is delayed past the window).
func waitForMove(t *testing.T, w *Watcher, oldPath, newPath string) {
	t.Helper()
	deadline := time.After(20 * time.Second)
	var seen []Event
	var pendingDeleted *Event
	for {
		select {
		case ev, ok := <-w.Events():
			require.True(t, ok, "events closed while waiting")
			if ev.Op == Moved && ev.OldPath == oldPath && ev.Path == newPath {
				return
			}
			if ev.Op == Deleted && ev.Path == oldPath {
				cp := ev
				pendingDeleted = &cp
				seen = append(seen, ev)
				continue
			}
			if pendingDeleted != nil && ev.Op == Created && ev.Path == newPath {
				if pendingDeleted.Inode != 0 && pendingDeleted.Inode == ev.Inode {
					return
				}
				if pendingDeleted.Hash != "" && pendingDeleted.Hash == ev.Hash {
					return
				}
			}
			seen = append(seen, ev)
		case <-deadline:
			t.Fatalf("timed out waiting for move %s -> %s; seen=%v", oldPath, newPath, seen)
		}
	}
}
