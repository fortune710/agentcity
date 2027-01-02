package citysync

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

// fakeClock only moves when a test says so.
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	waits map[chan time.Time]time.Time
	armed chan time.Duration // what each new timer waits for
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
		return ch
	}
	c.waits[ch] = c.now.Add(d)
	c.armed <- d
	return ch
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for ch, at := range c.waits {
		if !at.After(c.now) {
			ch <- c.now
			delete(c.waits, ch)
		}
	}
}

// autoRig runs an Auto against a sync whose outcomes the test chooses.
type autoRig struct {
	t        *testing.T
	root     string
	auto     *Auto
	clock    *fakeClock
	outcomes chan error
	calls    chan struct{}
	logs     *observer.ObservedLogs
	stop     func()
}

func newAutoRig(t *testing.T, root string, outcomes ...error) *autoRig {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".agentcity"), 0o755))
	rig := &autoRig{
		t: t, root: root, calls: make(chan struct{}, 100), outcomes: make(chan error, 100),
		clock: &fakeClock{
			now: time.Unix(1_800_000_000, 0), waits: map[chan time.Time]time.Time{}, armed: make(chan time.Duration, 100),
		},
	}
	for _, err := range outcomes {
		rig.outcomes <- err
	}
	core, logs := observer.New(zap.InfoLevel)
	rig.logs = logs
	rig.auto = NewAuto(AutoOptions{Root: root, Clock: rig.clock, Sync: func(context.Context) (Result, error) {
		var err error
		select {
		case err = <-rig.outcomes:
		default:
		}
		rig.calls <- struct{}{}
		return Result{CityID: "cty_1"}, err
	}})
	ctx, cancel := context.WithCancel(logging.IntoContext(context.Background(), zap.New(core)))
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.auto.Run(ctx)
	}()
	rig.stop = func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("auto sync did not stop")
		}
	}
	t.Cleanup(rig.stop)
	return rig
}

func (r *autoRig) synced() {
	r.t.Helper()
	select {
	case <-r.calls:
	case <-time.After(5 * time.Second):
		r.t.Fatal("no sync")
	}
}

func (r *autoRig) quiet() {
	r.t.Helper()
	select {
	case <-r.calls:
		r.t.Fatal("synced too soon")
	default:
	}
}

// waits returns how long the next timer is for.
func (r *autoRig) waits() time.Duration {
	r.t.Helper()
	select {
	case d := <-r.clock.armed:
		return d
	case <-time.After(5 * time.Second):
		r.t.Fatal("no timer")
		return 0
	}
}

func (r *autoRig) queue() (Pending, bool) { return OpenQueue(r.root).Load() }

// settled waits for the queue to reach what the test expects after a sync.
func (r *autoRig) settled(check func(Pending, bool) bool) Pending {
	r.t.Helper()
	require.Eventually(r.t, func() bool { return check(r.queue()) }, 5*time.Second, time.Millisecond)
	p, _ := r.queue()
	return p
}

func empty(_ Pending, ok bool) bool { return !ok }

func (r *autoRig) logged(event string) []map[string]any {
	var out []map[string]any
	for _, e := range r.logs.FilterMessage(event).All() {
		out = append(out, e.ContextMap())
	}
	return out
}

func TestAutoSyncWaitsForEditsToStop(t *testing.T) {
	r := newAutoRig(t, t.TempDir())
	r.synced() // at start, for whatever changed while it was not running

	r.auto.Changed()
	assert.Equal(t, 5*time.Second, r.waits())
	r.clock.advance(3 * time.Second)
	r.auto.Changed()
	assert.Equal(t, 5*time.Second, r.waits())
	r.clock.advance(4 * time.Second)
	r.quiet()
	r.clock.advance(time.Second)
	r.synced()
	r.quiet()
}

func TestAutoSyncDoesNotWaitForEver(t *testing.T) {
	r := newAutoRig(t, t.TempDir())
	r.synced()
	var last time.Duration
	for range 15 { // an agent writing every 4 seconds for a minute
		r.auto.Changed()
		last = r.waits()
		r.clock.advance(4 * time.Second)
	}
	assert.Equal(t, 4*time.Second, last, "a minute after the first change at the latest")
	r.synced()
}

func TestACommitSyncsAtOnce(t *testing.T) {
	r := newAutoRig(t, t.TempDir())
	r.synced()
	r.auto.Changed()
	r.waits()
	r.auto.Committed()
	r.synced()
}

func TestWhileOfflineChangesQueueUpAndReplay(t *testing.T) {
	root := t.TempDir()
	r := newAutoRig(t, root, nil, ErrUnavailable, ErrUnavailable, nil)
	r.synced()

	r.auto.Changed()
	r.waits()
	r.clock.advance(5 * time.Second)
	r.synced()
	assert.Equal(t, 5*time.Second, r.waits(), "first retry")
	p := r.settled(func(p Pending, ok bool) bool { return ok })
	assert.Equal(t, 1, p.Changes)
	assert.Equal(t, 1, p.Attempts)
	assert.NotEmpty(t, p.LastError)

	r.auto.Changed() // more work while offline does not hurry the retry
	assert.Equal(t, 5*time.Second, r.waits())
	r.settled(func(p Pending, ok bool) bool { return p.Changes == 2 })
	r.clock.advance(5 * time.Second)
	r.synced()
	assert.Equal(t, 10*time.Second, r.waits(), "then longer")
	r.clock.advance(10 * time.Second)
	r.synced()
	r.settled(empty)
	r.stop() // the queue is cleared a moment before that is logged

	require.NotEmpty(t, r.logged("sync.queue_enqueued"))
	flushed := r.logged("sync.queue_flushed")
	require.Len(t, flushed, 1)
	assert.EqualValues(t, 2, flushed[0]["queue_depth"])
	assert.Equal(t, "cty_1", flushed[0]["city_id"])
	assert.NotEmpty(t, flushed[0]["session_id"])
	assert.NotEmpty(t, r.logged("sync.autosync_triggered"))
}

func TestTheQueueSurvivesARestart(t *testing.T) {
	root := t.TempDir()
	first := newAutoRig(t, root, ErrUnavailable)
	first.synced()
	first.waits()
	first.settled(func(p Pending, ok bool) bool { return ok })
	first.auto.Changed()
	first.waits()
	first.settled(func(p Pending, ok bool) bool { return p.Changes == 1 })
	first.stop()

	second := newAutoRig(t, root, ErrUnavailable, nil)
	second.synced()
	assert.Equal(t, 10*time.Second, second.waits(), "the backoff carries on")
	second.clock.advance(10 * time.Second)
	second.synced()
	second.settled(empty)
}

func TestARefusalWaitsForTheNextChange(t *testing.T) {
	root := t.TempDir()
	r := newAutoRig(t, root, ErrRejected)
	r.synced()
	r.settled(func(p Pending, ok bool) bool { return ok })
	r.clock.advance(time.Hour)
	r.quiet() // sending the same thing again would not help
	r.auto.Changed()
	assert.Equal(t, 5*time.Second, r.waits())
	r.clock.advance(5 * time.Second)
	r.synced()
	r.settled(empty)
}

// The queue lives in the project, so it can hold anything.
func TestAQueueWithImpossibleCountsIsNotTrusted(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".agentcity"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".agentcity", "sync-queue.json"),
		[]byte(`{"attempts":-5,"changes":-7}`), 0o600))
	p, ok := OpenQueue(root).Load()
	require.True(t, ok)
	assert.Zero(t, p.Attempts)
	assert.Zero(t, p.Changes)
	for _, attempts := range []int{-5, 0} {
		assert.Equal(t, retryFirst, retryIn(attempts), "after %d", attempts)
	}
}

func TestRetriesSlowDownToFiveMinutes(t *testing.T) {
	for attempts, want := range map[int]time.Duration{
		1: 5 * time.Second, 2: 10 * time.Second, 4: 40 * time.Second, 7: 5 * time.Minute, 500: 5 * time.Minute,
	} {
		assert.Equal(t, want, retryIn(attempts), "after %d", attempts)
	}
}

func TestStoppingDoesNotWaitForTheServer(t *testing.T) {
	started := make(chan struct{})
	auto := NewAuto(AutoOptions{Root: t.TempDir(), Sync: func(ctx context.Context) (Result, error) {
		close(started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	}})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		auto.Run(ctx)
	}()
	<-started
	auto.Changed() // never blocks, even with a sync under way
	auto.Changed()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	_, err := os.Stat(filepath.Join(auto.root, ".agentcity", queueName))
	assert.True(t, err == nil || os.IsNotExist(err))
}

func TestAnUnreadableQueueIsStartedAfresh(t *testing.T) {
	root := t.TempDir()
	put(t, root, ".agentcity/"+queueName, "not json")
	_, ok := OpenQueue(root).Load()
	assert.False(t, ok)
	require.NoError(t, OpenQueue(root).Clear())
	require.NoError(t, OpenQueue(root).Clear(), "clearing nothing is fine")
}

func TestASkippedSyncLeavesNoTrace(t *testing.T) {
	root := t.TempDir()
	r := newAutoRig(t, root, ErrSkipped) // signed out, say
	r.synced()
	r.auto.Changed()
	assert.Equal(t, 5*time.Second, r.waits(), "the next change is tried again")
	_, queued := r.queue()
	assert.False(t, queued)
	assert.Empty(t, r.logged("sync.autosync_triggered"))
	r.clock.advance(5 * time.Second)
	r.synced()
}
