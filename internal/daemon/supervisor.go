package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/localserver"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/pathutil"
)

const (
	stateFile = "daemon.json"
	lockName  = "daemon.lock"

	defaultRescan = 10 * time.Minute
	defaultPoll   = 5 * time.Second
)

// ErrAlreadyRunning reports that another daemon holds the lock.
var ErrAlreadyRunning = errors.New("the daemon is already running")

// State describes the running daemon to other processes.
type State struct {
	PID       int       `json:"pid"`
	URL       string    `json:"url"`
	StartedAt time.Time `json:"startedAt"`
}

// Running reports whether a daemon serves the registry in dir, and its state.
// The state is empty for a moment while the daemon starts.
func Running(dir string) (State, bool, error) {
	var state State
	unlock, err := lockShared(filepath.Join(dir, lockName))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return state, false, nil
	case err == nil:
		unlock()
		return state, false, nil
	case !errors.Is(err, ErrLocked):
		return state, false, err
	}
	data, err := os.ReadFile(filepath.Join(dir, stateFile)) // #nosec G304 -- in the agentcity dir
	if err == nil {
		err = json.Unmarshal(data, &state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return state, true, fmt.Errorf("read daemon state: %w", err)
	}
	return state, true, nil
}

// lockDaemon takes the daemon's lock, waiting out a status check that holds it
// for a moment.
func lockDaemon(path string) (func(), error) {
	for attempt := 1; ; attempt++ {
		unlock, err := lockFile(path, false)
		if !errors.Is(err, ErrLocked) || attempt == 20 {
			return unlock, err
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// CitySync keeps one city's copy on a server up to date. Changed never blocks.
type CitySync interface {
	Changed()
	Run(ctx context.Context)
}

// SupervisorOptions configures Run. Zero durations use the defaults.
type SupervisorOptions struct {
	Registry    *Registry
	Host        string
	Port        int
	Preferences localserver.Preferences
	Discovery   DiscoveryOptions
	Rescan      time.Duration // between searches for new cities
	Poll        time.Duration // between checks of the registry file
	// Sync, when set, returns what keeps a city in step with a server. reload
	// asks for city.json to be shown again, and never blocks.
	Sync func(c City, reload func()) CitySync
}

type supervisor struct {
	opts    SupervisorOptions
	log     *zap.Logger
	server  *localserver.Server
	build   chan struct{}      // cities are built one at a time
	tracked map[string]*worker // by folder; owned by the Run loop
}

// Run is the daemon: it serves every registered city, keeps each one up to date
// and looks for new ones until ctx ends.
func Run(ctx context.Context, opts SupervisorOptions) error {
	if opts.Rescan <= 0 {
		opts.Rescan = defaultRescan
	}
	if opts.Poll <= 0 {
		opts.Poll = defaultPoll
	}
	dir := opts.Registry.dir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create agentcity dir: %w", err)
	}
	unlock, err := lockDaemon(filepath.Join(dir, lockName))
	if errors.Is(err, ErrLocked) {
		return ErrAlreadyRunning
	}
	if err != nil {
		return fmt.Errorf("lock daemon: %w", err)
	}
	defer unlock()
	server, err := localserver.Listen(localserver.Options{
		Host: opts.Host, Port: opts.Port, Preferences: opts.Preferences, Multi: true,
	})
	if err != nil {
		return fmt.Errorf("start local server: %w", err)
	}
	defer func() { _ = server.Close() }()
	changes, err := opts.Registry.Watch(ctx, opts.Poll)
	if err != nil {
		return err
	}
	state, err := json.Marshal(State{PID: os.Getpid(), URL: server.URL(), StartedAt: time.Now().UTC()})
	if err != nil {
		return fmt.Errorf("encode daemon state: %w", err)
	}
	statePath := filepath.Join(dir, stateFile)
	if err := pathutil.WriteFileAtomic(statePath, state, 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(statePath) }()

	s := &supervisor{
		opts: opts, log: logging.FromContext(ctx), server: server,
		build: make(chan struct{}, 1), tracked: map[string]*worker{},
	}
	s.log.Info("daemon.started", zap.String("event", "daemon.started"), zap.String("url", server.URL()))
	defer func() {
		s.stopAll()
		s.log.Info("daemon.stopped", zap.String("event", "daemon.stopped"))
	}()
	s.sync(ctx)
	rescanned := s.rescanLoop(ctx)
	for {
		select {
		case <-ctx.Done():
			<-rescanned // the loop closes it on the way out
			return nil
		case <-changes:
			s.sync(ctx)
		case <-rescanned:
			s.sync(ctx)
			s.retry()
		}
	}
}

// rescanLoop forgets deleted projects and discovers new ones, now and every
// opts.Rescan, and signals after each round.
func (s *supervisor) rescanLoop(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			s.rescan(ctx)
			select {
			case done <- struct{}{}:
			case <-ctx.Done():
				return
			}
			select {
			case <-time.After(s.opts.Rescan):
			case <-ctx.Done():
				return
			}
		}
	}()
	return done
}

func (s *supervisor) rescan(ctx context.Context) {
	// sync reports the cities this drops when it stops their workers.
	if _, err := s.opts.Registry.PruneMissing(); err != nil {
		s.failed("prune registry", "", err)
	}
	found, err := Discover(ctx, s.opts.Discovery)
	if err != nil && ctx.Err() == nil {
		s.failed("discover cities", "", err)
	}
	for _, f := range found {
		if _, err := s.opts.Registry.Register(f.Path, f.CityID, SourceDiscovery); err != nil {
			s.failed("register city", f.Path, err)
		}
	}
}

// sync starts and stops workers to match the registry.
func (s *supervisor) sync(ctx context.Context) {
	list, err := s.opts.Registry.List()
	if err != nil {
		s.failed("read registry", "", err)
		return
	}
	wanted := make(map[string]bool, len(list))
	for _, c := range list {
		wanted[c.Path] = true
		w, ok := s.tracked[c.Path]
		if ok && w.city.Source != c.Source {
			w.halt() // `init` or `up` made a discovered folder the user's own
			ok = false
		}
		if !ok {
			s.tracked[c.Path] = s.follow(ctx, c)
		}
	}
	for path, w := range s.tracked {
		if wanted[path] {
			continue
		}
		w.halt()
		delete(s.tracked, path)
		s.server.RemoveCity(viewID(path))
		s.log.Info("daemon.city_untracked",
			zap.String("event", "daemon.city_untracked"),
			zap.String("city_id", w.city.CityID), zap.String("path", path))
	}
}

// retry nudges the cities that could not be built yet.
func (s *supervisor) retry() {
	for _, w := range s.tracked {
		select {
		case w.retry <- struct{}{}:
		default:
		}
	}
}

func (s *supervisor) stopAll() {
	for _, w := range s.tracked {
		w.halt()
	}
}

func (s *supervisor) failed(step, path string, err error) {
	s.log.Warn("daemon.watch_error",
		zap.String("event", "daemon.watch_error"),
		zap.String("step", step), zap.String("path", path), zap.Error(err))
}

// failedCity reports a city's failure once, however often it is tried again.
func (s *supervisor) failedCity(w *worker, step string, err error) {
	// A missing file or folder is cheap to look for again and may soon be back.
	if errors.Is(err, fs.ErrNotExist) {
		w.failures = 0
	} else {
		w.failures++
	}
	if report := step + ": " + err.Error(); report != w.reported {
		w.reported = report
		s.failed(step, w.city.Path, err)
	}
}

// ViewID is what selects a registered city in the daemon's viewer, or "" for a
// folder that is not registered.
func (r *Registry) ViewID(cityPath string) (string, error) {
	path, err := canonicalPath(cityPath)
	if err != nil {
		return "", err
	}
	cities, err := r.List()
	if err != nil {
		return "", err
	}
	for _, c := range cities {
		if samePath(c.Path, path) {
			return viewID(c.Path), nil
		}
	}
	return "", nil
}

// viewID selects a city in the browser; it stays the same across restarts.
func viewID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return "c_" + hex.EncodeToString(sum[:6])
}
