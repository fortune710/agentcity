package daemon

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/localserver"
	"github.com/fortune710/agentcity/internal/protocol"
	"github.com/fortune710/agentcity/internal/watcher"
)

const (
	// A burst of file events becomes one rebuild once it has been quiet this
	// long, and continuous writes still rebuild this often.
	quietPeriod = 250 * time.Millisecond
	maxSettle   = 2 * time.Second
)

// worker keeps one city up to date.
type worker struct {
	city   City
	cancel context.CancelFunc
	done   chan struct{}
	retry  chan struct{}

	shown localserver.City // what the server was last given; empty until built
}

func (w *worker) halt() {
	w.cancel()
	<-w.done
}

func (s *supervisor) follow(parent context.Context, c City) *worker {
	ctx, cancel := context.WithCancel(parent)
	w := &worker{city: c, cancel: cancel, done: make(chan struct{}), retry: make(chan struct{}, 1)}
	s.log.Info("daemon.city_registered",
		zap.String("event", "daemon.city_registered"),
		zap.String("city_id", c.CityID), zap.String("path", c.Path), zap.String("source", string(c.Source)))
	go func() {
		defer close(w.done)
		s.run(ctx, w)
	}()
	return w
}

// run watches the city's folder and rebuilds it after changes.
func (s *supervisor) run(ctx context.Context, w *worker) {
	files := s.watch(ctx, w)
	if files == nil {
		return
	}
	defer func() {
		// Close flushes pending events, so somebody has to take them.
		go func() {
			for range files.Events() {
			}
		}()
		_ = files.Close()
	}()
	s.publish(ctx, w, files, nil)
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.retry:
			if w.shown.ID == "" {
				s.publish(ctx, w, files, nil)
			}
		case ev, ok := <-files.Events():
			if !ok {
				return
			}
			s.publish(ctx, w, files, settle(ctx, files.Events(), ev))
		}
	}
}

// watch starts watching, trying again at each rescan. It returns nil once ctx ends.
func (s *supervisor) watch(ctx context.Context, w *worker) *watcher.Watcher {
	for {
		files, err := watcher.New(watcher.Options{Root: w.city.Path, Debounce: 100 * time.Millisecond})
		if err == nil {
			if err = files.Start(ctx); err == nil {
				return files
			}
			_ = files.Close()
		}
		s.failed("watch city", w.city.Path, err)
		select {
		case <-ctx.Done():
			return nil
		case <-w.retry:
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
	previous, err := citybuild.Load(w.city.Path)
	if err != nil {
		s.failed("load city", w.city.Path, err)
		return
	}
	built, _, fileMetrics, err := citybuild.Rebuild(w.city.Path, previous)
	if err != nil {
		s.failed("build city", w.city.Path, err)
		return
	}
	if err := citybuild.Write(w.city.Path, built); err != nil {
		s.failed("write city", w.city.Path, err)
	}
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
	for _, b := range view.Snapshot.Buildings {
		if slices.Contains(changed, b.Path) {
			s.broadcast(view.ID, protocol.TypeBuildingUpdated, protocol.BuildingUpdated{
				BuildingID: b.ID, NewLoc: b.Loc, Language: b.Language, Tier: b.Tier,
			})
		}
	}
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
