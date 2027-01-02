package citysync

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/gitutil"
	"github.com/fortune710/agentcity/internal/logging"
)

// watchRefs calls moved when root's checkout, a branch or a remote branch
// moves, as a commit or a push does, until the returned function is called. A
// folder outside git has nothing to watch.
func watchRefs(ctx context.Context, root string, moved func()) (stop func()) {
	if !gitutil.IsRepo(root) {
		return func() {}
	}
	failed := func(err error) {
		logging.FromContext(ctx).Warn("sync.git_watch_failed",
			zap.String("event", "sync.git_watch_failed"), zap.Error(err))
	}
	gitDir, common, err := gitutil.Dirs(root)
	var w *fsnotify.Watcher
	if err == nil {
		w, err = fsnotify.NewWatcher()
	}
	if err != nil {
		failed(err)
		return func() {}
	}
	refs := filepath.Join(common, "refs")
	addTree(w, refs)
	if err := w.Add(gitDir); err != nil { // HEAD is replaced, not written to
		failed(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if movesRef(w, ev, gitDir, refs) {
					moved()
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				failed(err)
			}
		}
	}()
	return func() {
		_ = w.Close()
		<-done
	}
}

func addTree(w *fsnotify.Watcher, root string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = w.Add(path) // one that cannot be watched only delays a sync
		}
		return nil
	})
}

func movesRef(w *fsnotify.Watcher, ev fsnotify.Event, gitDir, refs string) bool {
	if !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Write) || strings.HasSuffix(ev.Name, ".lock") {
		return false
	}
	if ev.Name == filepath.Join(gitDir, "HEAD") {
		return true
	}
	rel, err := filepath.Rel(refs, ev.Name)
	if err != nil {
		return false
	}
	// A branch such as feature/x brings a folder, and may already be in it.
	if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
		addTree(w, ev.Name)
	}
	kind, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return kind == "heads" || kind == "remotes"
}
