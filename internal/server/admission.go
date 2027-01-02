package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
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

	// Its body is read first, so that a slow upload holds up only uploads.
	// Each holds no more than documentBody.sent of memory meanwhile.
	maxUploads        = 24
	maxUploadsPerUser = 3
	writeReadTimeout  = 30 * time.Second

	// A read of a whole city holds it in memory until it is sent. Anyone may
	// read a public one, so anonymous readers do not get all of these.
	maxReads          = 8
	maxReadsPerUser   = 3
	maxAnonymousReads = 4
)

// slots counts the heavy requests of one kind in progress, by user.
type slots struct {
	mu    sync.Mutex
	held  map[string]int
	total int
}

func newSlots() *slots { return &slots{held: map[string]int{}} }

// take reserves one of most slots, of which user may hold each, and returns how
// to give it back.
func (s *slots) take(user string, most, each int) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= most || s.held[user] >= each {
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

// admit reads the body of a whole-city write and then lets the write start, or
// asks the client to come back.
func (d Deps) admit(w http.ResponseWriter, r *http.Request, u *User) (release func(), ok bool) {
	uploaded, ok := d.uploads.take(u.ID, maxUploads, maxUploadsPerUser)
	if !ok {
		busy(w)
		return nil, false
	}
	defer uploaded()
	// Not every writer can set one, and the server's own timeout still applies.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(writeReadTimeout))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, documentBody.sent))
	if err != nil {
		badBody(w, err)
		return nil, false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	release, ok = d.writes.take(u.ID, maxWrites, maxWritesPerUser)
	if !ok {
		busy(w)
	}
	return release, ok
}

// admitRead lets a read of a whole city start, or asks the client to come
// back. u is nil for an anonymous reader, and those share one place in line.
func (d Deps) admitRead(w http.ResponseWriter, u *User) (release func(), ok bool) {
	who, each := "", maxAnonymousReads
	if u != nil {
		who, each = u.ID, maxReadsPerUser
	}
	release, ok = d.reads.take(who, maxReads, each)
	if !ok {
		busy(w)
	}
	return release, ok
}

// busy asks a client to try again shortly.
func busy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	writeError(w, http.StatusServiceUnavailable, "busy", "too busy with other requests, try again")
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
