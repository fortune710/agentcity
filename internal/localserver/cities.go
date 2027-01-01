package localserver

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/hooks"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/pathutil"
	"github.com/fortune710/agentcity/internal/protocol"
)

// City is one city of a multi-city server.
type City struct {
	ID       string // selects the city with ?city=; one ID per folder
	Name     string
	Root     string
	CityID   string
	Snapshot protocol.CitySnapshot
	Moves    hooks.MoveHintSink
}

type cityState struct {
	City
	resolved   string // Root with symlinks resolved
	hub        *Hub
	normalizer *hooks.Normalizer
	hook       http.Handler
}

func indexOf(buildings []protocol.SnapshotBuilding) hooks.MapIndex {
	index := hooks.MapIndex{}
	for _, b := range buildings {
		if b.Path != "" {
			index[b.Path] = b.ID
		}
	}
	return index
}

func newCityState(c City, hub *Hub) *cityState {
	norm := hooks.DefaultNormalizer(hooks.Options{
		Root:   c.Root,
		CityID: c.CityID,
		Index:  indexOf(c.Snapshot.Buildings),
	})
	return &cityState{
		City:       c,
		resolved:   pathutil.Resolve(c.Root),
		hub:        hub,
		normalizer: norm,
		hook: hooks.NewHandler(hooks.HandlerOptions{
			Normalizer: norm, Hub: hub, Moves: c.Moves, CityID: c.CityID,
		}),
	}
}

// PutCity adds a city, or replaces the one with the same ID and sends its
// viewers the new snapshot.
func (s *Server) PutCity(c City) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, replacing := s.cities[c.ID]
	if !replacing {
		s.cities[c.ID] = newCityState(c, NewHub(c.Snapshot, c.Root))
		return
	}
	s.cities[c.ID] = newCityState(c, old.hub)
	// A snapshot made of plain structs always encodes.
	body, _ := json.Marshal(c.Snapshot)
	_ = old.hub.Broadcast(protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: body})
}

// RemoveCity drops a city and disconnects its viewers.
func (s *Server) RemoveCity(id string) {
	s.mu.Lock()
	c, ok := s.cities[id]
	delete(s.cities, id)
	s.mu.Unlock()
	if ok {
		c.hub.closeAll()
	}
}

// BroadcastCity sends a sequenced event to one city's browsers. A snapshot
// also updates the buildings that agent hooks resolve to.
func (s *Server) BroadcastCity(id string, env protocol.Envelope) error {
	s.mu.RLock()
	c, ok := s.cities[id]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no city %q", id)
	}
	if err := c.hub.Broadcast(env); err != nil {
		return err
	}
	if env.Type == protocol.TypeCitySnapshot {
		c.normalizer.SetIndex(indexOf(c.hub.buildings()))
	}
	return nil
}

// sortedCities lists the cities by name; the first one is shown by default.
func (s *Server) sortedCities() []*cityState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*cityState, 0, len(s.cities))
	for _, c := range s.cities {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b *cityState) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// city returns the city with id, the default one for "", or nil.
func (s *Server) city(id string) *cityState {
	for _, c := range s.sortedCities() {
		if id == "" || c.ID == id {
			return c
		}
	}
	return nil
}

func (s *Server) handleCities(w http.ResponseWriter) {
	type entry struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Path string `json:"path"`
		Live bool   `json:"live"` // ?city= switches to it
	}
	list := []entry{}
	if s.multi {
		for _, c := range s.sortedCities() {
			list = append(list, entry{ID: c.ID, Name: c.Name, Path: c.Root, Live: true})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

// routeHook hands a hook to the city that owns the file or folder it names.
func (s *Server) routeHook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, hooks.MaxBodyBytes))
	if err != nil {
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	agent := strings.Trim(strings.TrimPrefix(r.URL.Path, "/hooks/"), "/")
	hints, err := s.router.Decode(agent, body)
	switch {
	case errors.Is(err, hooks.ErrUnknownAgent):
		http.NotFound(w, r)
		return
	case err != nil:
		http.Error(w, "malformed payload", http.StatusBadRequest)
		return
	}
	target := s.cityFor(hints)
	if target == nil {
		logging.FromContext(r.Context()).Debug("hook.unrouted",
			zap.String("event", "hook.unrouted"), zap.String("agent", agent))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	target.hook.ServeHTTP(w, r)
}

// cityFor picks the innermost city around a hinted file, or around the agent's
// folder when no file is named. Hints naming no folder go to an only city.
func (s *Server) cityFor(hints []hooks.RawHint) *cityState {
	cities := s.sortedCities()
	named := false
	for _, h := range hints {
		path := h.File
		switch {
		case path == "":
			path = h.Cwd
		case !filepath.IsAbs(path) && h.Cwd != "":
			path = filepath.Join(h.Cwd, path)
		}
		if !filepath.IsAbs(path) {
			continue
		}
		named = true
		if owner := innermost(cities, pathutil.Resolve(filepath.Clean(path))); owner != nil {
			return owner
		}
	}
	if !named && len(cities) == 1 {
		return cities[0]
	}
	return nil
}

func innermost(cities []*cityState, path string) *cityState {
	var best *cityState
	for _, c := range cities {
		if _, ok := pathutil.Within(c.resolved, path); ok && (best == nil || len(c.resolved) > len(best.resolved)) {
			best = c
		}
	}
	return best
}
