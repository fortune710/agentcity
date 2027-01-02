package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/localserver"
	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/protocol"
	"github.com/fortune710/agentcity/internal/watcher"
)

const (
	// A burst of file events becomes one rebuild once it has been quiet this
	// long, and continuous writes still rebuild this often.
	quietPeriod = 250 * time.Millisecond
	maxSettle   = 2 * time.Second

	// More edits than this at once, such as a branch switch, are told to
	// browsers by the snapshot alone, so that they do not fall behind.
	maxBuildingUpdates = 8
	// How often a city is rebuilt because city.json changed underneath.
	buildAttempts = 3
)

// rebuild is replaced by tests.
var rebuild = citybuild.Rebuild

// worker keeps one city up to date.
type worker struct {
	city   City
	cancel context.CancelFunc
	done   chan struct{}
	retry  chan struct{}
	sync   CitySync      // nil when nothing syncs
	reload chan struct{} // the sync rewrote city.json

	shown    localserver.City // what the server was last given; empty until built
	reported string           // the last failure logged, so retries stay quiet
	failures int              // failures in a row that trying again soon will not mend

	last   *city.City // the city as last built
	source []byte     // the city.json it was built from
}

func (w *worker) halt() {
	w.cancel()
	<-w.done
}

func (s *supervisor) follow(parent context.Context, c City) *worker {
	ctx, cancel := context.WithCancel(parent)
	w := &worker{
		city: c, cancel: cancel, done: make(chan struct{}),
		retry: make(chan struct{}, 1), reload: make(chan struct{}, 1),
	}
	if s.opts.Sync != nil {
		w.sync = s.opts.Sync(c, func() {
			select {
			case w.reload <- struct{}{}:
			default:
			}
		})
	}
	s.log.Info("daemon.city_registered",
		zap.String("event", "daemon.city_registered"),
		zap.String("city_id", c.CityID), zap.String("path", c.Path), zap.String("source", string(c.Source)))
	go func() {
		defer close(w.done)
		if w.sync != nil {
			synced := make(chan struct{})
			go func() {
				defer close(synced)
				w.sync.Run(ctx)
			}()
			defer func() { <-synced }()
		}
		s.run(ctx, w)
	}()
	return w
}

// run watches the city's folder and rebuilds it after changes. It starts over
// when the folder is replaced, as by a fresh clone.
func (s *supervisor) run(ctx context.Context, w *worker) {
	for {
		files := s.watch(ctx, w)
		if files == nil {
			return
		}
		lost := s.serve(ctx, w, files)
		// Close flushes pending events, so somebody has to take them.
		go func() {
			for range files.Events() {
			}
		}()
		_ = files.Close()
		if !lost {
			return
		}
		w.shown = localserver.City{} // the server needs the new watcher
	}
}

// serve keeps the city up to date through one watcher. It reports true when
// the watched folder is gone.
func (s *supervisor) serve(ctx context.Context, w *worker, files *watcher.Watcher) bool {
	s.publish(ctx, w, files, nil)
	for {
		// A city that could not be built may lack only a city.json, which is
		// written in a folder that is not watched.
		var again <-chan time.Time
		if w.shown.ID == "" {
			again = time.After(retryDelay(s.opts.Poll, w.failures))
		}
		select {
		case <-ctx.Done():
			return false
		case <-files.RootLost():
			return true
		case <-again:
			s.publish(ctx, w, files, nil)
		case <-w.retry:
			if w.shown.ID == "" {
				s.publish(ctx, w, files, nil)
			}
		case <-w.reload:
			s.publish(ctx, w, files, nil)
		case ev, ok := <-files.Events():
			if !ok {
				return false
			}
			s.publish(ctx, w, files, settle(ctx, files.Events(), ev))
			if w.sync != nil {
				w.sync.Changed()
			}
		}
	}
}

// watch starts watching, trying again at each rescan. It returns nil once ctx ends.
func (s *supervisor) watch(ctx context.Context, w *worker) *watcher.Watcher {
	for {
		// Watching a folder that is not there would succeed and see nothing.
		_, err := os.Stat(w.city.Path)
		var files *watcher.Watcher
		if err == nil {
			files, err = watcher.New(watcher.Options{Root: w.city.Path, Debounce: 100 * time.Millisecond})
		}
		if err == nil {
			if err = files.Start(ctx); err == nil {
				return files
			}
			_ = files.Close()
		}
		s.failedCity(w, "watch city", err)
		// Waiting for the next rescan could leave a new clone unwatched.
		select {
		case <-ctx.Done():
			return nil
		case <-w.retry:
		case <-time.After(retryDelay(s.opts.Poll, w.failures)):
		}
	}
}

// settle collects the paths changed by a burst of events.
func settle(ctx context.Context, events <-chan watcher.Event, first watcher.Event) []string {
	changed := []string{first.Path}
	limit := time.After(maxSettle)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return changed
			}
			if !slices.Contains(changed, ev.Path) {
				changed = append(changed, ev.Path)
			}
		case <-time.After(quietPeriod):
			return changed
		case <-limit:
			return changed
		case <-ctx.Done():
			return changed
		}
	}
}

// publish rebuilds the city and shows it. A folder without a readable
// city.json, such as another branch, keeps what was last shown.
func (s *supervisor) publish(ctx context.Context, w *worker, files *watcher.Watcher, changed []string) {
	select {
	case s.build <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-s.build }()
	built, fileMetrics, err := s.buildCity(w)
	if err != nil {
		s.failedCity(w, "build city", err)
		return
	}
	w.reported, w.failures = "", 0
	view := localserver.City{
		ID: viewID(w.city.Path), Name: built.Name, Root: w.city.Path, CityID: built.CityID,
		Snapshot: citybuild.Snapshot(built, fileMetrics), Moves: files,
	}
	if view.Name == "" {
		view.Name = filepath.Base(w.city.Path)
	}
	// Replacing a city resets what its agent hooks know, so it happens only
	// when the city's identity changes.
	if view.Name != w.shown.Name || view.CityID != w.shown.CityID {
		s.server.PutCity(view)
		w.shown = view
	} else {
		s.broadcast(view.ID, protocol.TypeCitySnapshot, view.Snapshot)
	}
	for _, update := range buildingUpdates(view.Snapshot.Buildings, changed) {
		s.broadcast(view.ID, protocol.TypeBuildingUpdated, update)
	}
}

// maxRetry is the longest wait between tries of a city that keeps failing.
const maxRetry = 5 * time.Minute

// retryDelay is poll while what is missing may just reappear, and doubles with
// each failure that costs a walk of the whole folder.
func retryDelay(poll time.Duration, failures int) time.Duration {
	return max(poll, min(poll<<min(failures, 16), maxRetry))
}

// buildCity lays the city out and saves it. city.json can change meanwhile, by a
// rename, a pin or `replan`, so the city is then built again from the new file
// instead of overwriting it.
func (s *supervisor) buildCity(w *worker) (*city.City, map[string]metrics.FileMetrics, error) {
	c := w.city
	file := cityFile(c.Path)
	for attempt := 1; ; attempt++ {
		before, err := readCityFile(file)
		if err != nil {
			return nil, nil, err
		}
		previous, err := city.ParseCityJSON(before)
		if err != nil {
			return nil, nil, err
		}
		// An unchanged file does not hold what was built from it in a folder that
		// is only read, so that is carried on: files keep their buildings.
		if w.last != nil && bytes.Equal(before, w.source) {
			previous = w.last
		}
		built, _, fileMetrics, err := rebuild(c.Path, previous)
		if err != nil {
			return nil, nil, err
		}
		w.last, w.source = built, before
		// A folder the user never added is only looked at, not written to.
		if c.Source == SourceDiscovery {
			return built, fileMetrics, nil
		}
		now, err := readCityFile(file)
		switch {
		case err != nil:
			return built, fileMetrics, nil // gone, as on another branch
		case !bytes.Equal(before, now):
			if attempt < buildAttempts {
				continue
			}
		default:
			if err := citybuild.Write(c.Path, built); err != nil {
				s.failed("write city", c.Path, err)
			}
		}
		return built, fileMetrics, nil
	}
}

func buildingUpdates(buildings []protocol.SnapshotBuilding, changed []string) []protocol.BuildingUpdated {
	if len(changed) > maxBuildingUpdates {
		return nil
	}
	var out []protocol.BuildingUpdated
	for _, b := range buildings {
		if slices.Contains(changed, b.Path) {
			out = append(out, protocol.BuildingUpdated{BuildingID: b.ID, NewLoc: b.Loc, Language: b.Language, Tier: b.Tier})
		}
	}
	return out
}

func (s *supervisor) broadcast(id, kind string, payload any) {
	body, err := json.Marshal(payload)
	if err == nil {
		err = s.server.BroadcastCity(id, protocol.Envelope{Type: kind, Payload: body})
	}
	if err != nil {
		s.failed("broadcast "+kind, id, err)
	}
}
