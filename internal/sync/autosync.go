package citysync

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/auth"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/logging"
)

const (
	autoDebounce = 5 * time.Second // of quiet before changes are sent
	autoMaxWait  = time.Minute     // however busy the folder is
	retryFirst   = 5 * time.Second
	retryMax     = 5 * time.Minute
)

// ErrSkipped is what AutoOptions.Sync returns when there is nothing it should
// do, as when no one is signed in.
var ErrSkipped = errors.New("sync skipped")

// Clock is the time auto sync runs by.
type Clock interface {
	Now() time.Time
	After(time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// AutoOptions says what an Auto keeps in step, and how.
type AutoOptions struct {
	Root  string
	Sync  func(context.Context) (Result, error)
	Clock Clock // nil for the real one
}

// Auto keeps a city in step with the server as its folder changes.
type Auto struct {
	root    string
	run     func(context.Context) (Result, error)
	clock   Clock
	queue   Queue
	session string // ties one run's log lines together
	wake    chan struct{}

	mu        sync.Mutex
	changes   int
	committed bool
}

// NewAuto returns an Auto that does nothing until Run.
func NewAuto(o AutoOptions) *Auto {
	if o.Clock == nil {
		o.Clock = realClock{}
	}
	return &Auto{
		root: o.Root, run: o.Sync, clock: o.Clock,
		queue: OpenQueue(o.Root), session: auth.NewRequestID(), wake: make(chan struct{}, 1),
	}
}

// Changed says that files changed. It never blocks.
func (a *Auto) Changed() { a.notify(false) }

// Committed says that a commit was made or a branch moved, which is worth
// sending at once. It never blocks.
func (a *Auto) Committed() { a.notify(true) }

func (a *Auto) notify(committed bool) {
	a.mu.Lock()
	a.changes++
	a.committed = a.committed || committed
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *Auto) take() (changes int, committed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	changes, committed = a.changes, a.committed
	a.changes, a.committed = 0, false
	return changes, committed
}

// schedule is when Run will next sync, and why.
type schedule struct {
	first, retryAt time.Time // of the changes waiting, and the backoff
	unsent         int       // changes not yet counted in the queue
	urgent         bool
	trigger        string
}

// Run syncs once, then whenever the folder changes, until ctx ends. While the
// server cannot be reached it tries again, less and less often.
func (a *Auto) Run(ctx context.Context) {
	// Watched before the first sync, so that no commit falls between them.
	defer watchRefs(ctx, a.root, a.Committed)()
	s := schedule{trigger: "start"}
	timer := a.clock.After(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.wake:
			if n, committed := a.take(); n > 0 {
				timer = a.clock.After(a.plan(ctx, &s, n, committed))
			}
		case <-timer:
			timer = nil
			if wait := a.attempt(ctx, &s); wait > 0 {
				timer = a.clock.After(wait)
			}
		}
	}
}

// plan notes n changes and returns how long to wait before sending them.
func (a *Auto) plan(ctx context.Context, s *schedule, n int, committed bool) time.Duration {
	if p, ok := a.queue.Load(); ok {
		p.Changes += n
		a.enqueue(ctx, p, 0)
	} else {
		s.unsent += n
	}
	now := a.clock.Now()
	if s.first.IsZero() {
		s.first = now
	}
	due := now.Add(autoDebounce)
	if last := s.first.Add(autoMaxWait); due.After(last) {
		due = last
	}
	if due.Before(s.retryAt) { // editing does not make the server come back
		due = s.retryAt
	}
	s.urgent = s.urgent || committed
	s.trigger = "change"
	if s.urgent {
		due, s.trigger = now, "commit"
	}
	return due.Sub(now)
}

// attempt syncs once. It returns how long to wait before trying again, or zero
// to wait for the next change.
func (a *Auto) attempt(ctx context.Context, s *schedule) time.Duration {
	pending, queued := a.queue.Load()
	trigger, start := s.trigger, a.clock.Now()
	res, err := a.run(ctx)
	if ctx.Err() != nil {
		return 0 // stopping, which says nothing about the server
	}
	s.first, s.retryAt, s.urgent, s.trigger = time.Time{}, time.Time{}, false, "retry"
	if errors.Is(err, ErrSkipped) {
		s.unsent = 0
		return 0
	}
	a.log(ctx, "sync.autosync_triggered", res.CityID, pending.Changes+s.unsent, zap.String("trigger", trigger),
		zap.Int64("duration_ms", a.clock.Now().Sub(start).Milliseconds()))
	if err == nil {
		s.unsent = 0
		if queued {
			if err := a.queue.Clear(); err != nil {
				logging.FromContext(ctx).Warn("sync.queue_failed", zap.String("event", "sync.queue_failed"), zap.Error(err))
			}
			a.log(ctx, "sync.queue_flushed", res.CityID, pending.Changes,
				zap.Int64("duration_ms", a.clock.Now().Sub(start).Milliseconds()))
		}
		return 0
	}
	var wait time.Duration
	if !queued {
		pending = Pending{Since: start}
	}
	pending.Changes += s.unsent
	pending.Attempts++
	pending.LastError = err.Error()
	s.unsent = 0
	// Anything else, such as a refused city, would fail the same way again.
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrConflict) {
		wait = retryIn(pending.Attempts)
		s.retryAt = a.clock.Now().Add(wait)
	}
	a.enqueue(ctx, pending, wait, zap.Error(err))
	return wait
}

func (a *Auto) enqueue(ctx context.Context, p Pending, wait time.Duration, fields ...zap.Field) {
	if err := a.queue.save(p); err != nil {
		fields = append(fields, zap.NamedError("queue_error", err))
	}
	if wait > 0 {
		fields = append(fields, zap.Int64("retry_in_ms", wait.Milliseconds()))
	}
	a.log(ctx, "sync.queue_enqueued", "", p.Changes, fields...)
}

func (a *Auto) log(ctx context.Context, event, cityID string, depth int, fields ...zap.Field) {
	if cityID == "" {
		if c, err := citybuild.Load(a.root); err == nil {
			cityID = c.CityID
		}
	}
	logging.FromContext(ctx).Info(event, append(fields, zap.String("event", event),
		zap.String("session_id", a.session), zap.String("city_id", cityID), zap.Int("queue_depth", depth))...)
}

// retryIn doubles the wait with every failure, up to five minutes.
func retryIn(attempts int) time.Duration {
	if attempts > 7 {
		return retryMax
	}
	return min(retryFirst<<max(attempts-1, 0), retryMax)
}
