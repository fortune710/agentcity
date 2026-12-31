package watcher

import (
	"sync"
	"time"
)

// DefaultMoveWindow is the Rename/Create pairing buffer duration.
const DefaultMoveWindow = 500 * time.Millisecond

type pendingMove struct {
	ev    Event
	timer Timer
	gen   uint64
}

// MoveBuffer pairs Rename and Create events within a time window.
type MoveBuffer struct {
	window  time.Duration
	clock   Clock
	emit    func(Event)
	mu      sync.Mutex
	renamed []*pendingMove
	created []*pendingMove
	seq     uint64
}

// NewMoveBuffer constructs a pairing buffer. window defaults to 500ms.
func NewMoveBuffer(window time.Duration, clock Clock, emit func(Event)) *MoveBuffer {
	if window <= 0 {
		window = DefaultMoveWindow
	}
	if clock == nil {
		clock = realClock{}
	}
	if emit == nil {
		emit = func(Event) {}
	}
	return &MoveBuffer{window: window, clock: clock, emit: emit}
}

// Push accepts a debounced event and emits paired or passthrough results.
func (m *MoveBuffer) Push(ev Event) {
	switch ev.Op {
	case Modified, Deleted:
		m.emit(ev)
	case Renamed:
		if created, ok := m.takeMatch(&m.created, ev); ok {
			m.emit(pairEvents(ev, created))
			return
		}
		m.hold(&m.renamed, ev, Deleted)
	case Created:
		if renamed, ok := m.takeMatch(&m.renamed, ev); ok {
			m.emit(pairEvents(renamed, ev))
			return
		}
		m.hold(&m.created, ev, Created)
	default:
		m.emit(ev)
	}
}

func pairEvents(renamed, created Event) Event {
	if renamed.Path == created.Path {
		return Event{Op: Modified, Path: created.Path, Hash: created.Hash, Inode: created.Inode}
	}
	hash := created.Hash
	if hash == "" {
		hash = renamed.Hash
	}
	inode := created.Inode
	if inode == 0 {
		inode = renamed.Inode
	}
	return Event{Op: Moved, Path: created.Path, OldPath: renamed.Path, Hash: hash, Inode: inode}
}

func eventsMatch(renamed, created Event) bool {
	if renamed.Path == created.Path {
		return true
	}
	if renamed.Hash != "" && renamed.Hash == created.Hash {
		return true
	}
	if renamed.Inode != 0 && renamed.Inode == created.Inode {
		return true
	}
	return false
}

func (m *MoveBuffer) takeMatch(list *[]*pendingMove, ev Event) (Event, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, item := range *list {
		var renamed, created Event
		if ev.Op == Created {
			renamed, created = item.ev, ev
		} else {
			renamed, created = ev, item.ev
		}
		if !eventsMatch(renamed, created) {
			continue
		}
		item.timer.Stop()
		*list = append((*list)[:i], (*list)[i+1:]...)
		return item.ev, true
	}
	// When rename metadata was lost (lookup miss) but exactly one candidate is
	// pending on the other side, pair them — common under busy -race CI.
	if len(*list) == 1 {
		item := (*list)[0]
		var renamed, created Event
		if ev.Op == Created {
			renamed, created = item.ev, ev
		} else {
			renamed, created = ev, item.ev
		}
		if solePairable(renamed, created) {
			item.timer.Stop()
			*list = (*list)[:0]
			return item.ev, true
		}
	}
	return Event{}, false
}

func solePairable(renamed, created Event) bool {
	if renamed.Path == "" || created.Path == "" || renamed.Path == created.Path {
		return false
	}
	renameMetaMissing := renamed.Hash == "" && renamed.Inode == 0
	createMetaMissing := created.Hash == "" && created.Inode == 0
	return renameMetaMissing || createMetaMissing
}

func (m *MoveBuffer) hold(list *[]*pendingMove, ev Event, fallback Op) {
	m.mu.Lock()
	m.seq++
	gen := m.seq
	item := &pendingMove{ev: ev, gen: gen}
	item.timer = m.clock.AfterFunc(m.window, func() { m.expire(list, gen, fallback) })
	*list = append(*list, item)
	m.mu.Unlock()
}

func (m *MoveBuffer) expire(list *[]*pendingMove, gen uint64, fallback Op) {
	m.mu.Lock()
	var found *pendingMove
	for i, item := range *list {
		if item.gen != gen {
			continue
		}
		found = item
		*list = append((*list)[:i], (*list)[i+1:]...)
		break
	}
	m.mu.Unlock()
	if found == nil {
		return
	}
	ev := found.ev
	ev.Op = fallback
	if fallback == Deleted {
		ev.OldPath = ""
	}
	m.emit(ev)
}

// Flush emits unpaired pending events immediately.
func (m *MoveBuffer) Flush() {
	m.mu.Lock()
	renamed := m.renamed
	created := m.created
	m.renamed = nil
	m.created = nil
	m.mu.Unlock()
	for _, item := range renamed {
		item.timer.Stop()
		ev := item.ev
		ev.Op = Deleted
		m.emit(ev)
	}
	for _, item := range created {
		item.timer.Stop()
		ev := item.ev
		ev.Op = Created
		m.emit(ev)
	}
}
