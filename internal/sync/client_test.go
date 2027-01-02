package citysync

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

// server answers each request with what reply says and remembers the request.
type server struct {
	seen    []string
	bodies  [][]byte
	sent    []int // bytes on the wire
	status  int
	reply   string
	headers http.Header
}

func (s *server) client(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.seen = append(s.seen, r.Method+" "+r.URL.Path)
		s.headers = r.Header.Clone()
		wire, _ := io.ReadAll(r.Body)
		s.sent = append(s.sent, len(wire))
		var body []byte
		if len(wire) > 0 {
			require.Equal(t, "gzip", r.Header.Get("Content-Encoding"))
			zr, err := gzip.NewReader(bytes.NewReader(wire))
			require.NoError(t, err)
			body, err = io.ReadAll(zr)
			require.NoError(t, err)
		}
		s.bodies = append(s.bodies, body)
		if s.status != 0 {
			w.WriteHeader(s.status)
		}
		_, _ = io.WriteString(w, s.reply)
	}))
	t.Cleanup(srv.Close)
	return &Client{Host: srv.URL, Token: "session-secret", Header: http.Header{"X-Agentcity-Command": {"sync"}}}
}

func TestClientSendsGzippedChanges(t *testing.T) {
	var buildings []city.Building
	for i := range 500 {
		buildings = append(buildings, lot(fmt.Sprintf("b_%06d", i), fmt.Sprintf("core/file%d.go", i), float64(i*3), 0))
	}
	doc := aDocument(buildings...)
	s := &server{status: http.StatusCreated, reply: `{"cityId":"cty_1","version":1,"layoutHash":"l","metricsHash":"m"}`}
	c := s.client(t)
	ctx := context.Background()

	state, err := c.Create(ctx, doc)
	require.NoError(t, err)
	assert.Equal(t, State{CityID: "cty_1", Version: 1, LayoutHash: "l", MetricsHash: "m"}, state)
	var sent Document
	require.NoError(t, json.Unmarshal(s.bodies[0], &sent))
	assert.Equal(t, doc, sent)
	assert.Less(t, s.sent[0], len(s.bodies[0])*40/100, "gzip saves at least 60%")
	assert.Equal(t, s.sent[0], c.Uploaded)
	assert.Equal(t, "Bearer session-secret", s.headers.Get("Authorization"))
	assert.Equal(t, "sync", s.headers.Get("X-Agentcity-Command"))
	assert.NotEmpty(t, s.headers.Get("X-Request-Id"))

	s.status, s.reply = http.StatusOK, `{"cityId":"cty_1","version":2}`
	_, err = c.Head(ctx, "cty_1")
	require.NoError(t, err)
	_, err = c.Patch(ctx, "cty_1", 1, []Op{{Op: "remove", Path: "/buildings/b_000001"}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"baseVersion":1,"ops":[{"op":"remove","path":"/buildings/b_000001"}]}`, string(s.bodies[2]))
	s.reply = `{"cityId":"cty_1","version":7,"visibility":"private","document":{"name":"demo"}}`
	remote, err := c.Get(ctx, "cty_1")
	require.NoError(t, err)
	assert.EqualValues(t, 7, remote.Version)
	assert.Equal(t, "demo", remote.Document.Name)
	assert.Equal(t, "private", remote.Visibility)
	assert.Equal(t, []string{
		"POST /v1/cities", "GET /v1/cities/cty_1/head", "PATCH /v1/cities/cty_1", "GET /v1/cities/cty_1",
	}, s.seen)
}

func TestClientTellsFailuresApart(t *testing.T) {
	s := &server{reply: `{"error":{"message":"why\u001b[2J it failed"}}`}
	c := s.client(t)
	ctx := context.Background()
	for status, want := range map[int]error{
		401: ErrUnauthorized, 403: ErrForbidden, 404: ErrNotFound, 409: ErrConflict,
		400: ErrRejected, 413: ErrRejected, 415: ErrRejected, 422: ErrRejected,
		429: ErrUnavailable, 500: ErrUnavailable, 503: ErrUnavailable, 302: ErrUnavailable,
	} {
		s.status = status
		_, err := c.Head(ctx, "cty_1")
		require.ErrorIs(t, err, want, "%d", status)
		assert.Contains(t, err.Error(), "why[2J it failed", "shown without control characters")
		assert.NotContains(t, err.Error(), "session-secret")
	}
	s.status, s.reply = 200, "<html>"
	_, err := c.Head(ctx, "cty_1")
	require.Error(t, err)

	c.Host = "http://127.0.0.1:1"
	_, err = c.Head(ctx, "cty_1")
	require.ErrorIs(t, err, ErrUnavailable)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = c.Head(cancelled, "cty_1")
	require.ErrorIs(t, err, context.Canceled)
}
