package watcher

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// MinDebounce is the shortest allowed per-file debounce window.
	MinDebounce = 75 * time.Millisecond
	// MaxDebounce is the longest allowed per-file debounce window.
	MaxDebounce = 150 * time.Millisecond
	// DefaultDebounce is the default per-file debounce window.
	DefaultDebounce = 100 * time.Millisecond
)

// Clock is a time source used by debounce and move pairing.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) Timer
}

// Timer is a stoppable delayed callback.
type Timer interface {
	Stop() bool
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) AfterFunc(d time.Duration, fn func()) Timer {
	return time.AfterFunc(d, fn)
}

func clampDebounce(d time.Duration) time.Duration {
	if d <= 0 {
		return DefaultDebounce
	}
	if d < MinDebounce {
		return MinDebounce
	}
	if d > MaxDebounce {
		return MaxDebounce
	}
	return d
}

func isEditorTemp(path string) bool {
	base := filepath.Base(path)
	if strings.HasSuffix(base, "~") {
		return true
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".tmp", ".swp", ".swx", ".swo":
		return true
	default:
		return false
	}
}

type pendingDebounce struct {
	ev    Event
	timer Timer
	gen   uint64
}

// Debouncer collapses per-path bursts and atomic saves.
type Debouncer struct {
	delay   time.Duration
	clock   Clock
	emit    func(Event)
	mu      sync.Mutex
	pending map[string]*pendingDebounce
	seq     uint64
}

// NewDebouncer constructs a per-path debouncer. delay is clamped to 75–150ms.
func NewDebouncer(delay time.Duration, clock Clock, emit func(Event)) *Debouncer {
	if clock == nil {
		clock = realClock{}
	}
	if emit == nil {
		emit = func(Event) {}
	}
	return &Debouncer{
		delay:   clampDebounce(delay),
		clock:   clock,
		emit:    emit,
		pending: make(map[string]*pendingDebounce),
	}
}

// Push records a raw event and resets the path timer.
func (d *Debouncer) Push(ev Event) {
	if ev.Path == "" || isEditorTemp(ev.Path) {
		return
	}
	d.mu.Lock()
	if prev, ok := d.pending[ev.Path]; ok {
		prev.timer.Stop()
		ev = coalesce(prev.ev, ev)
	}
	d.seq++
	gen := d.seq
	path := ev.Path
	item := &pendingDebounce{ev: ev, gen: gen}
	item.timer = d.clock.AfterFunc(d.delay, func() { d.fire(path, gen) })
	d.pending[path] = item
	d.mu.Unlock()
}

func coalesce(prev, next Event) Event {
	out := next
	if prev.Hash != "" && out.Hash == "" {
		out.Hash = prev.Hash
	}
	if prev.Inode != 0 && out.Inode == 0 {
		out.Inode = prev.Inode
	}
	switch {
	case prev.Op == Created && (next.Op == Modified || next.Op == Created):
		out.Op = Created
	case prev.Op == Renamed && (next.Op == Created || next.Op == Modified):
		out.Op = Modified
	case prev.Op == Modified && next.Op == Created:
		out.Op = Modified
	case next.Op == Deleted || next.Op == Renamed:
		out.Op = next.Op
	case prev.Op == Created:
		out.Op = Created
	}
	return out
}

func (d *Debouncer) fire(path string, gen uint64) {
	d.mu.Lock()
	item, ok := d.pending[path]
	if !ok || item.gen != gen {
		d.mu.Unlock()
		return
	}
	delete(d.pending, path)
	ev := item.ev
	d.mu.Unlock()
	d.emit(ev)
}

// Flush emits every pending event immediately.
func (d *Debouncer) Flush() {
	d.mu.Lock()
	items := d.pending
	d.pending = make(map[string]*pendingDebounce)
	d.mu.Unlock()
	for _, item := range items {
		item.timer.Stop()
		d.emit(item.ev)
	}
}
