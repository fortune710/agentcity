package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSync records what a city's sync is told.
type fakeSync struct {
	mu               sync.Mutex
	changes          int
	running, stopped bool
	reload           func()
}

func (f *fakeSync) Changed() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changes++
}

func (f *fakeSync) Run(ctx context.Context) {
	f.mu.Lock()
	f.running = true
	f.mu.Unlock()
	<-ctx.Done()
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
}

func (f *fakeSync) seen() (changes int, running, stopped bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.changes, f.running, f.stopped
}

func TestTheSupervisorTellsEachCitysSync(t *testing.T) {
	reg := Open(t.TempDir())
	alpha := project(t, t.TempDir(), "alpha")
	_, err := reg.Register(alpha, "", SourceInit)
	require.NoError(t, err)
	told := &fakeSync{}
	var followed City
	d := startDaemonWith(t, reg, SupervisorOptions{Sync: func(c City, reload func()) CitySync {
		followed, told.reload = c, reload
		return told
	}})
	d.serves(t, "alpha")
	require.Eventually(t, func() bool { _, running, _ := told.seen(); return running }, eventually, tick)
	assert.Equal(t, SourceInit, followed.Source)

	require.NoError(t, os.WriteFile(filepath.Join(alpha, "util.go"), []byte("package main\n"), 0o600))
	require.Eventually(t, func() bool { n, _, _ := told.seen(); return n > 0 }, eventually, tick)

	told.reload() // after a sync moved buildings; it must not block
	told.reload()

	_, err = reg.Untrack(alpha)
	require.NoError(t, err)
	require.Eventually(t, func() bool { _, _, stopped := told.seen(); return stopped }, eventually, tick)
	d.serves(t)
}
