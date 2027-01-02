package logging_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// collector is a fake PostHog that keeps everything it is sent.
type collector struct {
	mu   sync.Mutex
	body strings.Builder
}

func (c *collector) sent() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.body.String()
}

func newCollector(t *testing.T) (*collector, string) {
	t.Helper()
	c := &collector{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		c.body.Write(b)
		c.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return c, srv.URL
}

// The consent text promises versions, platforms, command names and timings: not
// where someone's projects are or what they are called.
func TestShippedLogsLeaveOutPathsAndFileNames(t *testing.T) {
	sink, url := newCollector(t)
	dir := t.TempDir()
	inst, err := logging.New(logging.Options{
		LogDir: dir, ShipToPostHog: true, PostHogToken: fakeProjectToken(), PostHogHost: url,
	})
	require.NoError(t, err)
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	inst.Logger.With(zap.String("path", home+"/code/acme-merger")).Warn("daemon.watch_error",
		zap.String("old_path", "plans/acquisition.go"),
		zap.String("step", "build city"),
		zap.Error(errors.New("open "+home+"/My Projects/acme-merger/x.go: permission denied")),
		zap.String("detail", `watch "C:\Users\bo\acme-merger" failed`),
		zap.Strings("fields", []string{"/srv/acme-merger", "theme"}),
		zap.String("url", "http://127.0.0.1:4747"))
	require.NoError(t, inst.Shutdown(context.Background()))

	sent := sink.sent()
	assert.NotContains(t, sent, "acme-merger")
	assert.NotContains(t, sent, "acquisition")
	for _, kept := range []string{"daemon.watch_error", "build city", "permission denied", "theme", "http://127.0.0.1:4747", "[path]"} {
		assert.Contains(t, sent, kept)
	}
	local, err := os.ReadFile(filepath.Join(dir, "agentcity.log"))
	require.NoError(t, err)
	assert.Contains(t, string(local), "acme-merger")
	assert.Contains(t, string(local), "acquisition.go")
}

// A daemon runs for weeks; `telemetry off` must not wait for its restart.
func TestShippingStopsWhenItIsNoLongerAllowed(t *testing.T) {
	sink, url := newCollector(t)
	var allowed atomic.Bool
	allowed.Store(true)
	inst, err := logging.New(logging.Options{
		LogDir: t.TempDir(), ShipToPostHog: true, PostHogToken: fakeProjectToken(), PostHogHost: url,
		ShipWhile: allowed.Load,
	})
	require.NoError(t, err)
	inst.Logger.Info("before.opt_out")
	allowed.Store(false)
	inst.Logger.With(zap.String("city_id", "cty_1")).Info("after.opt_out")
	require.NoError(t, inst.Shutdown(context.Background()))

	assert.Contains(t, sink.sent(), "before.opt_out")
	assert.NotContains(t, sink.sent(), "after.opt_out")
}

// Names hold spaces, quotes and colons, so where a path ends cannot be told.
func TestShippedLogsLeaveNothingOfAnAwkwardPath(t *testing.T) {
	sink, url := newCollector(t)
	people := t.TempDir()
	home := filepath.Join(people, "sam")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	inst, err := logging.New(logging.Options{
		LogDir: t.TempDir(), ShipToPostHog: true, PostHogToken: fakeProjectToken(), PostHogHost: url,
	})
	require.NoError(t, err)
	for _, message := range []string{
		"open " + home + "/Bo's Clients/secret-one/x.go: permission denied",
		"stat /srv/logs 10:30/secret-two: no such file or directory",
		`open "/srv/say "hi"/secret-three": file exists`,
		"lstat " + home + "antha/clients/secret-four: not a directory",
		"dir:/srv/secret-five",
		"merge of plans/secret-six.go failed",
		`read C:\Users\Bo O'Neil\secret-seven: Access is denied.`,
	} {
		inst.Logger.Warn("daemon.watch_error", zap.Error(errors.New(message)))
		inst.Logger.Info(message)
	}
	inst.Logger.Info("nested", zap.Any("cities", []map[string]any{
		{"path": "/srv/secret-eight", "where": "/srv/secret-nine", "name": "kept-name"},
	}), zap.Strings("fields", []string{"/srv/secret-ten", "kept-field"}))
	require.NoError(t, inst.Shutdown(context.Background()))

	sent := sink.sent()
	for _, leaked := range []string{"secret-", "Clients", "Neil", "antha", "clients"} {
		assert.NotContains(t, sent, leaked)
	}
	for _, kept := range []string{
		"permission denied", "no such file or directory", "file exists", "not a directory",
		"Access is denied.", "merge of [path]", "kept-name", "kept-field",
	} {
		assert.Contains(t, sent, kept)
	}
}
