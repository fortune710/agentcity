package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	citysync "github.com/fortune710/agentcity/internal/sync"
)

const (
	// maxOps is far more than one sync of a large city sends.
	maxOps = 100_000

	// A whole-city write can hold tens of megabytes, so only a few run at once.
	maxWrites        = 6
	maxWritesPerUser = 2
	writeReadTimeout = 30 * time.Second
)

// writeSlots counts the whole-city writes in progress, by user.
type writeSlots struct {
	mu    sync.Mutex
	held  map[string]int
	total int
}

// take reserves a slot for user and returns how to give it back.
func (s *writeSlots) take(user string) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= maxWrites || s.held[user] >= maxWritesPerUser {
		return nil, false
	}
	s.total++
	s.held[user]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.total--
		if s.held[user]--; s.held[user] == 0 {
			delete(s.held, user)
		}
	}, true
}

// admit lets a whole-city write start, or asks the client to come back. The
// body must then arrive promptly, as a slow one keeps its slot.
func (d Deps) admit(w http.ResponseWriter, r *http.Request, u *User) (release func(), ok bool) {
	release, ok = d.writes.take(u.ID)
	if !ok {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "busy", "too many syncs at once, try again")
		return nil, false
	}
	// Not every writer can set one, and the server's own timeout still applies.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(writeReadTimeout))
	return release, true
}

// opList is a change's operations. No more than maxOps are read, so that a
// small compressed request cannot make the server hold millions.
type opList struct {
	ops     []citysync.Op
	tooMany bool
}

// UnmarshalJSON reads the list one operation at a time.
func (l *opList) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('[') {
		return errors.New("ops must be a list")
	}
	for dec.More() {
		if len(l.ops) == maxOps {
			l.tooMany = true
			return nil
		}
		var op citysync.Op
		if err := dec.Decode(&op); err != nil {
			return err
		}
		l.ops = append(l.ops, op)
	}
	return nil
}
