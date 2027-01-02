package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/auth"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/daemon"
)

// syncServer answers as a server holding nothing would.
type syncServer struct {
	url     string
	command string // that requests must come from
	status  int

	mu    sync.Mutex
	calls []string
}

func (s *syncServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func newSyncServer(t *testing.T, home string) *syncServer {
	t.Helper()
	s := &syncServer{command: "sync"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.calls = append(s.calls, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		assert.Equal(t, "Bearer session-1", r.Header.Get("Authorization"))
		assert.Equal(t, s.command, r.Header.Get("X-AgentCity-Command"))
		if s.status != 0 {
			w.WriteHeader(s.status)
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = io.WriteString(w, `{"cityId":"cty_`+strings.Repeat("a", 24)+`","version":1}`)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	t.Setenv("AGENTCITY_SERVER", srv.URL)
	_, err := auth.NewTokenStore(filepath.Join(home, ".config", "agentcity")).Save(s.url, auth.Credential{Token: "session-1"})
	require.NoError(t, err)
	return s
}

func project(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "shop")
	require.NoError(t, os.MkdirAll(root, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
	_, err := execute(t, "init", root)
	require.NoError(t, err)
	return root
}

func TestSyncCommand(t *testing.T) {
	isolateDaemon(t)
	home, _ := isolateAuth(t)
	root := project(t)
	srv := newSyncServer(t, home)

	out, err := execute(t, "sync", root, "--dry-run")
	require.NoError(t, err)
	assert.Contains(t, out, "shop: would send 1 building. Nothing was sent.")
	assert.Empty(t, srv.calls)
	before, err := citybuild.Load(root)
	require.NoError(t, err)
	assert.Empty(t, before.Buildings, "a dry run writes nothing")

	out, err = execute(t, "sync", root)
	require.NoError(t, err)
	assert.Regexp(t, `shop: first sync, 1 building, [0-9.]+ kB sent`, out)
	assert.Contains(t, out, "private")
	after, err := citybuild.Load(root)
	require.NoError(t, err)
	assert.Equal(t, "cty_"+strings.Repeat("a", 24), after.CityID)
	assert.Len(t, after.Buildings, 1, "sync lays the city out first")
}

func TestSyncAllSkipsWhatWasOnlyDiscovered(t *testing.T) {
	isolateDaemon(t)
	home, _ := isolateAuth(t)
	first, second := project(t), project(t)
	found := filepath.Join(t.TempDir(), "downloaded")
	require.NoError(t, os.MkdirAll(found, 0o750))
	_, err := execute(t, "init", found)
	require.NoError(t, err)
	dir, err := daemon.DefaultDir()
	require.NoError(t, err)
	registry := daemon.Open(dir)
	_, err = registry.Untrack(found)
	require.NoError(t, err)
	require.NoError(t, os.Remove(registry.Path()))
	for path, source := range map[string]daemon.Source{
		first: daemon.SourceInit, second: daemon.SourceUp, found: daemon.SourceDiscovery,
	} {
		_, err = registry.Register(path, "", source)
		require.NoError(t, err)
	}
	require.NoError(t, os.RemoveAll(filepath.Join(second, ".agentcity")))
	// A download can ship a city.json that names a city, and notes of a sync.
	downloaded, err := citybuild.Load(found)
	require.NoError(t, err)
	downloaded.CityID = "cty_" + strings.Repeat("a", 24)
	require.NoError(t, citybuild.Write(found, downloaded))
	srv := newSyncServer(t, home)
	require.NoError(t, os.WriteFile(filepath.Join(found, ".agentcity", "sync.json"), []byte(
		`{"server":"`+srv.url+`","cityId":"`+downloaded.CityID+`","version":1}`), 0o600))

	out, err := execute(t, "sync", "--all")
	require.ErrorContains(t, err, "1 city could not be synced")
	assert.Contains(t, out, "shop: first sync")
	assert.Contains(t, out, "run agentcity init")
	assert.Contains(t, out, "skipped")
	assert.Len(t, srv.calls, 1, "a folder that only discovery found is not uploaded")

	// Once its user has synced it by name, it is theirs to keep in step.
	_, err = execute(t, "sync", found)
	require.NoError(t, err)
	out, err = execute(t, "sync", "--all")
	require.Error(t, err)
	assert.NotContains(t, out, "skipped")
}

func TestSyncSaysWhatToDo(t *testing.T) {
	isolateDaemon(t)
	home, _ := isolateAuth(t)
	root := project(t)

	_, err := execute(t, "sync", root)
	require.ErrorContains(t, err, "--host")
	t.Setenv("AGENTCITY_SERVER", "http://127.0.0.1:1")
	_, err = execute(t, "sync", root)
	require.ErrorContains(t, err, "agentcity login")

	srv := newSyncServer(t, home)
	_, err = execute(t, "sync", root, "--all")
	require.ErrorContains(t, err, "not both")
	_, err = execute(t, "sync", t.TempDir())
	require.ErrorContains(t, err, "agentcity init")
	srv.status = http.StatusUnauthorized
	_, err = execute(t, "sync", root)
	require.ErrorContains(t, err, "agentcity login")
	srv.status = 0
	_, err = execute(t, "sync", root)
	require.NoError(t, err)
	srv.status = http.StatusForbidden
	_, err = execute(t, "sync", root)
	require.ErrorContains(t, err, "ask its owner")
	srv.status = http.StatusNotFound
	_, err = execute(t, "sync", root)
	require.ErrorContains(t, err, "another server")
}
