package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestWatcherLogsProcessedAndMovePaired(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "seed.go"), []byte("package seed\n"), 0o600))

	w, err := New(Options{Root: root, Debounce: MinDebounce, MoveWindow: 10 * time.Second})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { _ = w.Close() })

	time.Sleep(150 * time.Millisecond)
	created := filepath.Join(root, "pkg", "hello.go")
	require.NoError(t, os.WriteFile(created, []byte("package inner\n"), 0o600))
	waitFor(t, w, func(ev Event) bool { return ev.Op == Created && ev.Path == "pkg/hello.go" })

	renamed := filepath.Join(root, "pkg", "renamed.go")
	require.NoError(t, os.Rename(created, renamed))
	waitForMove(t, w, "pkg/hello.go", "pkg/renamed.go")

	require.Eventually(t, func() bool {
		return logs.FilterMessage("watcher.event_processed").Len() > 0
	}, 3*time.Second, 20*time.Millisecond)
	require.Eventually(t, func() bool {
		return logs.FilterMessage("watcher.move_paired").Len() > 0
	}, 3*time.Second, 20*time.Millisecond)
}
