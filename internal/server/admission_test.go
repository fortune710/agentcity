package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWholeCityWritesAreFewAtOnce(t *testing.T) {
	writes := newSlots()
	take := func(user string) (func(), bool) { return writes.take(user, maxWrites, maxWritesPerUser) }
	first, ok := take("a")
	require.True(t, ok)
	_, ok = take("a")
	require.True(t, ok)
	_, ok = take("a")
	assert.False(t, ok, "one user does not take them all")
	for _, user := range []string{"b", "b", "c", "c"} {
		_, ok = take(user)
		require.True(t, ok)
	}
	_, ok = take("d")
	assert.False(t, ok, "the server only holds so many")
	first()
	_, ok = take("d")
	assert.True(t, ok)
}

func TestABusyServerSaysWhenToComeBack(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPrivate)
	deps.writes, deps.uploads = &slots{held: map[string]int{}, total: maxWrites}, newSlots()
	req := httptest.NewRequest(http.MethodPost, "/v1/cities", nil)
	req.Header.Set("Authorization", "Bearer owner-token")
	rec := httptest.NewRecorder()
	NewHandler(deps).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "2", rec.Header().Get("Retry-After"))
}

func TestOnlySoManyOperationsAreRead(t *testing.T) {
	var body struct{ Ops opList }
	require.NoError(t, json.Unmarshal([]byte(`{"ops":[{"op":"remove","path":"/a"}]}`), &body))
	assert.Len(t, body.Ops.ops, 1)
	assert.False(t, body.Ops.tooMany)
	require.Error(t, json.Unmarshal([]byte(`{"ops":{}}`), &body))
	require.Error(t, json.Unmarshal([]byte(`{"ops":[1]}`), &body))
}

// stalledBody is an upload that starts and then sends nothing.
type stalledBody struct {
	reading, release chan struct{}
	once             sync.Once
}

func (b *stalledBody) Read([]byte) (int, error) {
	b.once.Do(func() { close(b.reading) })
	<-b.release
	return 0, io.EOF
}

func TestASlowUploadHoldsNoWriteSlot(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPrivate)
	handler := NewHandler(deps)
	post := func(body io.Reader) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/cities", body)
		req.Header.Set("Authorization", "Bearer owner-token")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	release := make(chan struct{})
	var stalled sync.WaitGroup
	defer stalled.Wait()
	defer close(release)
	for range maxWritesPerUser {
		body := &stalledBody{reading: make(chan struct{}), release: release}
		stalled.Add(1)
		go func() {
			defer stalled.Done()
			post(body)
		}()
		<-body.reading
	}

	rec := post(strings.NewReader("{}"))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "it is read and judged: %s", rec.Body)
}

// noBuildings is a store that holds no buildings of any city.
type noBuildings struct{ SyncStore }

func (noBuildings) Buildings(context.Context, string, string, string, int) ([]BuildingDoc, error) {
	return nil, nil
}

func TestOnlySoManyWholeCitiesAreReadAtOnce(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPublic)
	deps.Sync, deps.reads = noBuildings{}, newSlots()
	for range maxAnonymousReads {
		_, ok := deps.reads.take("", maxReads, maxAnonymousReads)
		require.True(t, ok)
	}
	handler := NewHandler(deps)
	get := func(headers ...string) *httptest.ResponseRecorder {
		return serve(handler, http.MethodGet, "/v1/cities/"+testCityID, headers...)
	}

	rec := get()
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "2", rec.Header().Get("Retry-After"))
	assert.Equal(t, http.StatusOK, get(as("owner-token")...).Code,
		"anonymous readers leave room for signed-in ones")
	assert.Equal(t, http.StatusOK, get(as("owner-token")...).Code, "a finished read gives its place back")
	page := serve(handler, http.MethodGet, "/v1/cities/"+testCityID+"?buildings=none")
	assert.Equal(t, http.StatusOK, page.Code, "a page's outline holds no buildings, so it needs no place")
}
