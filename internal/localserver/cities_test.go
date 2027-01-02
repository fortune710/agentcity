package localserver

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/protocol"
)

func snapshotWith(name string, paths ...string) protocol.CitySnapshot {
	snap := protocol.CitySnapshot{Name: name, Buildings: []protocol.SnapshotBuilding{}}
	for _, p := range paths {
		snap.Buildings = append(snap.Buildings, protocol.SnapshotBuilding{ID: "b_" + name + "_" + p, Path: p})
	}
	return snap
}

func twoCities(t *testing.T) (srv *Server, rootA, rootB string) {
	t.Helper()
	srv = startServer(t, Options{Multi: true})
	rootA, rootB = t.TempDir(), t.TempDir()
	srv.PutCity(City{ID: "a", Name: "alpha", Root: rootA, Snapshot: snapshotWith("alpha", "main.go")})
	srv.PutCity(City{ID: "b", Name: "beta", Root: rootB, Snapshot: snapshotWith("beta", "main.go")})
	return srv, rootA, rootB
}

func watchCity(t *testing.T, srv *Server, query string) (*websocket.Conn, protocol.CitySnapshot) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	conn, resp, err := websocket.Dial(ctx, "ws://"+srv.Addr()+"/ws"+query, nil)
	require.NoError(t, err)
	if resp.Body != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn, nextSnapshot(ctx, t, conn)
}

func nextSnapshot(ctx context.Context, t *testing.T, conn *websocket.Conn) protocol.CitySnapshot {
	t.Helper()
	env := readEnvelope(ctx, t, conn)
	require.Equal(t, protocol.TypeCitySnapshot, env.Type)
	var snap protocol.CitySnapshot
	require.NoError(t, json.Unmarshal(env.Payload, &snap))
	return snap
}

func postHook(t *testing.T, srv *Server, agent string, payload map[string]any) int {
	t.Helper()
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	res, err := http.Post(srv.URL()+"/hooks/"+agent, "application/json", strings.NewReader(string(body)))
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, res.Body)
	require.NoError(t, res.Body.Close())
	return res.StatusCode
}

func edit(cwd, file string) map[string]any {
	return map[string]any{
		"hook_event_name": "PostToolUse", "session_id": "s1", "tool_name": "Edit",
		"cwd": cwd, "tool_input": map[string]string{"file_path": file},
	}
}

func nextAgentEvent(t *testing.T, conn *websocket.Conn) protocol.AgentEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	env := readEnvelope(ctx, t, conn)
	var ev protocol.AgentEvent
	require.NoError(t, json.Unmarshal(env.Payload, &ev))
	return ev
}

func TestMultiCityWebSocketServesTheRequestedCity(t *testing.T) {
	srv, _, _ := twoCities(t)
	_, snap := watchCity(t, srv, "?city=b")
	assert.Equal(t, "beta", snap.Name)
	_, snap = watchCity(t, srv, "")
	assert.Equal(t, "alpha", snap.Name, "without ?city= the first city by name is shown")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, res, err := websocket.Dial(ctx, "ws://"+srv.Addr()+"/ws?city=nope", nil)
	require.Error(t, err)
	require.NotNil(t, res)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestMultiCityListsCities(t *testing.T) {
	srv, rootA, rootB := twoCities(t)
	res, err := http.Get(srv.URL() + "/api/cities")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	var got []map[string]any
	require.NoError(t, json.NewDecoder(res.Body).Decode(&got))
	// live: ?city= switches to it, which a single-city server cannot do.
	assert.Equal(t, []map[string]any{
		{"id": "a", "name": "alpha", "path": rootA, "live": true},
		{"id": "b", "name": "beta", "path": rootB, "live": true},
	}, got)
}

func TestHooksReachOnlyTheCityThatOwnsTheFile(t *testing.T) {
	srv, rootA, rootB := twoCities(t)
	connA, _ := watchCity(t, srv, "?city=a")
	connB, _ := watchCity(t, srv, "?city=b")

	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit(rootB, filepath.Join(rootB, "main.go"))))
	ev := nextAgentEvent(t, connB)
	assert.Equal(t, "b_beta_main.go", ev.BuildingID)

	// The file wins over the folder the agent happens to run in.
	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit(rootB, filepath.Join(rootA, "main.go"))))
	ev = nextAgentEvent(t, connA)
	assert.Equal(t, "b_alpha_main.go", ev.BuildingID, "B's event above must not be queued for A")

	// A relative file is resolved against the agent's folder.
	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit(rootA, "main.go")))
	assert.Equal(t, "b_alpha_main.go", nextAgentEvent(t, connA).BuildingID)
}

func TestHooksOutsideEveryCityAreIgnored(t *testing.T) {
	srv, _, _ := twoCities(t)
	outside := t.TempDir()
	assert.Equal(t, http.StatusNoContent, postHook(t, srv, "claude", edit(outside, filepath.Join(outside, "x.go"))))
	assert.Equal(t, http.StatusNoContent, postHook(t, srv, "claude", edit("", "x.go")), "no folder to choose by")
	assert.Equal(t, http.StatusNotFound, postHook(t, srv, "nobody", edit(outside, "x.go")))

	res, err := http.Post(srv.URL()+"/hooks/claude", "application/json", strings.NewReader("{"))
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusBadRequest, res.StatusCode)
}

func TestHookWithoutAFolderGoesToTheOnlyCity(t *testing.T) {
	srv := startServer(t, Options{Multi: true})
	assert.Equal(t, http.StatusNoContent, postHook(t, srv, "claude", edit("", "main.go")), "no city yet")
	srv.PutCity(City{ID: "a", Name: "alpha", Root: t.TempDir(), Snapshot: snapshotWith("alpha", "main.go")})
	conn, _ := watchCity(t, srv, "")
	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit("", "main.go")))
	assert.Equal(t, "b_alpha_main.go", nextAgentEvent(t, conn).BuildingID)
}

func TestHooksReachACityOpenedThroughASymlink(t *testing.T) {
	srv, rootA, _ := twoCities(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(rootA, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	conn, _ := watchCity(t, srv, "?city=a")
	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit(link, filepath.Join(link, "main.go"))))
	assert.Equal(t, "b_alpha_main.go", nextAgentEvent(t, conn).BuildingID)
}

func TestNewSnapshotUpdatesClientsAndHookIndex(t *testing.T) {
	srv, rootA, _ := twoCities(t)
	conn, _ := watchCity(t, srv, "?city=a")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	body, err := json.Marshal(snapshotWith("alpha", "main.go", "new.go"))
	require.NoError(t, err)
	require.NoError(t, srv.BroadcastCity("a", protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: body}))
	assert.Len(t, nextSnapshot(ctx, t, conn).Buildings, 2)
	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit(rootA, "new.go")))
	assert.Equal(t, "b_alpha_new.go", nextAgentEvent(t, conn).BuildingID)

	srv.PutCity(City{ID: "a", Name: "alpha", Root: rootA, Snapshot: snapshotWith("alpha", "third.go")})
	assert.Len(t, nextSnapshot(ctx, t, conn).Buildings, 1, "replacing a city keeps its viewers")
	require.Equal(t, http.StatusAccepted, postHook(t, srv, "claude", edit(rootA, "third.go")))
	assert.Equal(t, "b_alpha_third.go", nextAgentEvent(t, conn).BuildingID)

	require.Error(t, srv.BroadcastCity("nope", protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: body}))
}

func TestRemoveCityDisconnectsItsViewers(t *testing.T) {
	srv, _, _ := twoCities(t)
	conn, _ := watchCity(t, srv, "?city=a")
	srv.RemoveCity("a")
	srv.RemoveCity("a")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err := conn.Read(ctx)
	require.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	_, snap := watchCity(t, srv, "")
	assert.Equal(t, "beta", snap.Name)
}

func TestMultiServerWithoutCitiesHasNothingToShow(t *testing.T) {
	srv := startServer(t, Options{Multi: true})
	res, err := http.Get(srv.URL() + "/ws")
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	require.Error(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated}))
}

// A page on another site can point its own name at 127.0.0.1.
func TestALoopbackServerAnswersOnlyToItsOwnNames(t *testing.T) {
	srv := startServer(t, Options{Multi: true})
	_, port, err := net.SplitHostPort(srv.Addr())
	require.NoError(t, err)
	get := func(host string) int {
		req, err := http.NewRequest(http.MethodGet, srv.URL()+"/api/cities", nil)
		require.NoError(t, err)
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		return res.StatusCode
	}
	for _, host := range []string{"127.0.0.1:" + port, "localhost:" + port, "LocalHost:" + port, "[::1]:" + port} {
		assert.Equal(t, http.StatusOK, get(host), host)
	}
	for _, host := range []string{"evil.example:" + port, "127.0.0.1.nip.io:" + port, "localhost:1"} {
		assert.Equal(t, http.StatusForbidden, get(host), host)
	}
}

func TestPreviewsNeverShowSecretsOrFollowLinksOut(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	require.NoError(t, os.WriteFile(outside, []byte("private"), 0o600))
	paths := []string{
		"main.go", ".env", "deploy/.env.production", "tls/server.PEM", "id_ed25519", ".npmrc",
		"prod.env", "Secrets.env", "secrets.toml", "secret.txt", "secrets", ".git-credentials", ".htpasswd",
		"infra/terraform.tfstate", "infra/terraform.tfstate.backup",
	}
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte("hunter2"), 0o600))
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.go")); err == nil {
		paths = append(paths, "link.go")
	}
	hub := NewHub(snapshotWith("x", paths...), root)
	assert.Equal(t, "hunter2", hub.preview("b_x_main.go").Preview)
	for _, p := range paths[1:] {
		got := hub.preview("b_x_" + p).Preview
		assert.NotContains(t, got, "hunter2", p)
		assert.NotContains(t, got, "private", p)
	}
}
