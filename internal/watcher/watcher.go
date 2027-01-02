package watcher

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/scanner"
)

type fileMeta struct {
	hash  string
	inode uint64
}

// Options configures a recursive filesystem watcher.
type Options struct {
	Root       string
	Debounce   time.Duration
	MoveWindow time.Duration
	Clock      Clock
	OnStale    StaleHook
}

// Watcher recursively watches a tree and emits normalized events.
type Watcher struct {
	rootLost chan struct{}
	lost     sync.Once
	root     string
	opts     Options
	fs       *fsnotify.Watcher
	ignorer  *scanner.IgnoreMatcher
	events   chan Event
	debounce *Debouncer
	moves    *MoveBuffer
	clock    Clock
	onStale  StaleHook

	mu      sync.Mutex
	meta    map[string]fileMeta
	started bool
	closed  bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	emitMu       sync.RWMutex // held while sending on events and closing it
	eventsClosed bool
}

// New constructs a watcher for root. Call Start to begin watching.
func New(opts Options) (*Watcher, error) {
	if opts.Root == "" {
		return nil, fmt.Errorf("watcher root is required")
	}
	abs, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("abs: %w", err)
	}
	ignorer, err := scanner.NewIgnoreMatcher(abs)
	if err != nil {
		return nil, err
	}
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("fsnotify: %w", err)
	}
	clock := opts.Clock
	if clock == nil {
		clock = realClock{}
	}
	w := &Watcher{
		root:    abs,
		opts:    opts,
		fs:      fsw,
		ignorer: ignorer,
		events:  make(chan Event, 64),

		rootLost: make(chan struct{}),
		clock:    clock,
		onStale:  opts.OnStale,
		meta:     make(map[string]fileMeta),
	}
	w.moves = NewMoveBuffer(opts.MoveWindow, clock, w.dispatch)
	w.debounce = NewDebouncer(opts.Debounce, clock, w.moves.Push)
	return w, nil
}

// RootLost is closed when the watched folder itself is removed or renamed
// away. Nothing under a folder of the same name is watched after that.
func (w *Watcher) RootLost() <-chan struct{} { return w.rootLost }

// Events returns the normalized event stream.
func (w *Watcher) Events() <-chan Event {
	return w.events
}

// HintMove injects a move hint from agent hooks before the fsnotify pairing window.
// from and to are repo-relative slash paths. The destination may not exist on disk yet,
// so this bypasses the binary sniff used for filesystem events.
func (w *Watcher) HintMove(from, to string) {
	from = filepath.ToSlash(strings.TrimSpace(from))
	to = filepath.ToSlash(strings.TrimSpace(to))
	if from == "" || to == "" || from == to {
		return
	}
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return
	}
	logging.L().Info("watcher.move_hint",
		zap.String("event", "watcher.move_hint"),
		zap.String("path", to),
		zap.String("old_path", from),
	)
	ev := Event{Op: Moved, Path: to, OldPath: from}
	if w.onStale != nil {
		w.onStale(ev.Path, w.clock.Now())
	}
	w.deliver(ev)
}

// Start registers watches and begins the event loop.
func (w *Watcher) Start(ctx context.Context) error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return fmt.Errorf("watcher closed")
	}
	if w.started {
		w.mu.Unlock()
		return nil
	}
	w.started = true
	runCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.mu.Unlock()

	if err := w.addTree(w.root); err != nil {
		cancel()
		return err
	}
	w.wg.Add(1)
	go w.loop(runCtx)
	return nil
}

// Close stops watching, flushes pending events, and closes the event channel.
func (w *Watcher) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	cancel := w.cancel
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	err := w.fs.Close()
	w.wg.Wait()
	w.debounce.Flush()
	w.moves.Flush()
	w.emitMu.Lock()
	defer w.emitMu.Unlock()
	w.eventsClosed = true
	close(w.events)
	return err
}

func (w *Watcher) loop(ctx context.Context) {
	defer w.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			w.handle(ev)
		case _, ok := <-w.fs.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *Watcher) handle(ev fsnotify.Event) {
	rel, err := filepath.Rel(w.root, ev.Name)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
			w.lost.Do(func() { close(w.rootLost) })
		}
		return
	}

	info, statErr := os.Stat(ev.Name)
	if ev.Has(fsnotify.Create) && statErr == nil && info.IsDir() {
		if w.ignorer.Match(rel+"/") || w.ignorer.Match(rel) {
			return
		}
		_ = w.addTree(ev.Name)
		w.scanNewDir(ev.Name)
		return
	}

	if w.skipFile(rel) {
		return
	}

	switch {
	case ev.Has(fsnotify.Rename):
		meta := w.lookup(rel)
		w.forget(rel)
		// Bypass debounce so Rename/Create reach MoveBuffer in the same
		// fsnotify burst (debounce delay was dropping pairs under -race CI).
		w.moves.Push(Event{Op: Renamed, Path: rel, Hash: meta.hash, Inode: meta.inode})
	case ev.Has(fsnotify.Remove):
		meta := w.lookup(rel)
		w.forget(rel)
		w.moves.Push(Event{Op: Renamed, Path: rel, Hash: meta.hash, Inode: meta.inode})
	case ev.Has(fsnotify.Create):
		if statErr != nil || info.IsDir() || scanner.IsBinaryFile(ev.Name) {
			return
		}
		// Inode first (HashFile is slow under -race); pair moves on inode.
		meta := w.rememberInode(rel, ev.Name)
		w.moves.Push(Event{Op: Created, Path: rel, Inode: meta.inode})
		go w.fillHash(rel, ev.Name)
	case ev.Has(fsnotify.Write):
		if statErr != nil || info.IsDir() || scanner.IsBinaryFile(ev.Name) {
			return
		}
		meta := w.remember(rel, ev.Name)
		w.debounce.Push(Event{Op: Modified, Path: rel, Hash: meta.hash, Inode: meta.inode})
	}
}

func (w *Watcher) skipFile(rel string) bool {
	if w.ignorer.Match(rel) || scanner.IsSkippedByExtension(rel) || isEditorTemp(rel) {
		return true
	}
	return false
}

func (w *Watcher) addTree(root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(w.root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (w.ignorer.Match(rel+"/") || w.ignorer.Match(rel)) {
				return filepath.SkipDir
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			if addErr := w.fs.Add(path); addErr != nil {
				return nil
			}
			return nil
		}
		if rel != "." && !w.skipFile(rel) {
			w.remember(rel, path)
		}
		return nil
	})
}

func (w *Watcher) scanNewDir(dir string) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(w.root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if w.skipFile(rel) || scanner.IsBinaryFile(path) {
			return nil
		}
		meta := w.rememberInode(rel, path)
		w.moves.Push(Event{Op: Created, Path: rel, Inode: meta.inode})
		go w.fillHash(rel, path)
		return nil
	})
}

func (w *Watcher) rememberInode(rel, abs string) fileMeta {
	meta := fileMeta{inode: fileInode(abs)}
	w.mu.Lock()
	w.meta[rel] = meta
	w.mu.Unlock()
	return meta
}

func (w *Watcher) fillHash(rel, abs string) {
	if scanner.IsBinaryFile(abs) {
		return
	}
	hash, err := scanner.HashFile(abs)
	if err != nil || hash == "" {
		return
	}
	w.mu.Lock()
	if m, ok := w.meta[rel]; ok {
		m.hash = hash
		w.meta[rel] = m
	}
	w.mu.Unlock()
}

func (w *Watcher) remember(rel, abs string) fileMeta {
	if scanner.IsBinaryFile(abs) {
		return fileMeta{}
	}
	hash, err := scanner.HashFile(abs)
	if err != nil {
		hash = ""
	}
	meta := fileMeta{hash: hash, inode: fileInode(abs)}
	w.mu.Lock()
	w.meta[rel] = meta
	w.mu.Unlock()
	return meta
}

func (w *Watcher) lookup(rel string) fileMeta {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.meta[rel]
}

func (w *Watcher) forget(rel string) {
	w.mu.Lock()
	delete(w.meta, rel)
	w.mu.Unlock()
}

func (w *Watcher) dispatch(ev Event) {
	if ev.Op == Created || ev.Op == Modified || ev.Op == Moved {
		abs := filepath.Join(w.root, filepath.FromSlash(ev.Path))
		if scanner.IsBinaryFile(abs) {
			return
		}
		if w.onStale != nil {
			w.onStale(ev.Path, w.clock.Now())
		}
	}
	logging.L().Info("watcher.event_processed",
		zap.String("event", "watcher.event_processed"),
		zap.String("op", ev.Op.String()),
		zap.String("path", ev.Path),
	)
	if ev.Op == Moved {
		logging.L().Info("watcher.move_paired",
			zap.String("event", "watcher.move_paired"),
			zap.String("path", ev.To()),
			zap.String("old_path", ev.From()),
		)
	}
	w.deliver(ev)
}

// deliver sends ev unless the channel has been closed: a timer or a move hint
// can still be delivering while Close runs.
func (w *Watcher) deliver(ev Event) {
	w.emitMu.RLock()
	defer w.emitMu.RUnlock()
	if !w.eventsClosed {
		w.events <- ev
	}
}
