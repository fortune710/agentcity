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

func TestListenBindsLoopbackDefaultPort(t *testing.T) {
	srv := startServer(t, Options{Port: 4747})
	host, port, err := net.SplitHostPort(srv.Addr())
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", host)
	assert.Equal(t, "4747", port)
}

func TestListenFallsBackWhenPortOccupied(t *testing.T) {
	ln, err := listenRetry(t, "127.0.0.1:4747")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	srv := startServer(t, Options{Port: 4747})
	host, port, err := net.SplitHostPort(srv.Addr())
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", host)
	assert.NotEqual(t, "4747", port)
	assert.GreaterOrEqual(t, atoiPort(t, port), 4748)
}

func listenRetry(t *testing.T, addr string) (net.Listener, error) {
	t.Helper()
	var last error
	for i := 0; i < 20; i++ {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		last = err
		time.Sleep(10 * time.Millisecond)
	}
	return nil, last
}

func TestHealthz(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	res, err := http.Get(srv.URL() + "/healthz")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Contains(t, string(body), "ok")
}

func TestPreferencesDefaults(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	res, err := http.Get(srv.URL() + "/api/preferences")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var prefs Preferences
	require.NoError(t, json.NewDecoder(res.Body).Decode(&prefs))
	assert.Equal(t, "random", prefs.Weather)
	assert.Equal(t, "daylight", prefs.TimeOfDay)
	assert.Equal(t, "auto", prefs.ReducedEffects)
}

func TestServesEmbeddedSPA(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	res, err := http.Get(srv.URL() + "/")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Contains(t, strings.ToLower(string(body)), "html")
}

func TestServesEmbeddedAssetAndSPAFallback(t *testing.T) {
	srv := startServer(t, Options{Port: 0})

	index, err := http.Get(srv.URL() + "/index.html")
	require.NoError(t, err)
	defer func() { _ = index.Body.Close() }()
	assert.Equal(t, http.StatusOK, index.StatusCode)

	fallback, err := http.Get(srv.URL() + "/city/demo")
	require.NoError(t, err)
	defer func() { _ = fallback.Body.Close() }()
	body, err := io.ReadAll(fallback.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, fallback.StatusCode)
	assert.Contains(t, strings.ToLower(string(body)), "html")
}

func TestListenHonorsCustomHostAndPreferences(t *testing.T) {
	srv := startServer(t, Options{
		Host: "127.0.0.1",
		Port: 0,
		Preferences: Preferences{
			Weather:        "rain",
			TimeOfDay:      "night",
			ReducedEffects: "on",
		},
	})
	res, err := http.Get(srv.URL() + "/api/preferences")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	var prefs Preferences
	require.NoError(t, json.NewDecoder(res.Body).Decode(&prefs))
	assert.Equal(t, "rain", prefs.Weather)
	assert.Equal(t, "night", prefs.TimeOfDay)
	assert.Equal(t, "on", prefs.ReducedEffects)
}

func TestPreferencesNormalized(t *testing.T) {
	got, invalid := Preferences{Weather: "sunny", TimeOfDay: "night"}.Normalized()
	assert.Equal(t, Preferences{Weather: "random", TimeOfDay: "night", ReducedEffects: "auto"}, got)
	assert.Equal(t, []string{"weather"}, invalid)

	got, invalid = Preferences{}.Normalized()
	assert.Equal(t, DefaultPreferences(), got)
	assert.Empty(t, invalid)
}

func TestWebSocketRejectsCrossSiteOrigin(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	req, err := http.NewRequest(http.MethodGet, srv.URL()+"/ws", nil)
	require.NoError(t, err)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	req.Header.Set("Origin", "http://evil.example")

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusForbidden, res.StatusCode)
}

func TestWebSocketSnapshotOnConnect(t *testing.T) {
	snap := protocol.CitySnapshot{
		Name: "demo",
		Buildings: []protocol.SnapshotBuilding{
			{ID: "b_abc", Path: "main.go", Language: "go", Tier: "house", Loc: 12, LotStatus: "occupied"},
		},
	}
	srv := startServer(t, Options{Port: 0, Snapshot: snap})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	env := readEnvelope(ctx, t, conn)
	assert.Equal(t, protocol.TypeCitySnapshot, env.Type)
	assert.Equal(t, env.Seq, env.SnapshotSeq)
	assert.Greater(t, env.Seq, uint64(0))

	var got protocol.CitySnapshot
	require.NoError(t, json.Unmarshal(env.Payload, &got))
	require.Len(t, got.Buildings, 1)
	assert.Equal(t, "go", got.Buildings[0].Language)
	assert.Equal(t, "house", got.Buildings[0].Tier)
}

func TestWebSocketAllowsLocalhostOrigin(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	_, port, err := net.SplitHostPort(srv.Addr())
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := dialWS(ctx, t, srv, "http://localhost:"+port)
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	env := readEnvelope(ctx, t, conn)
	assert.Equal(t, protocol.TypeCitySnapshot, env.Type)
}

func TestDiffRequestReturnsFilePreview(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))

	snap := protocol.CitySnapshot{
		Buildings: []protocol.SnapshotBuilding{
			{ID: "b_abc", Path: "main.go", Language: "go", Tier: "house"},
		},
	}
	srv := startServer(t, Options{Port: 0, Snapshot: snap, Root: root})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	_ = readEnvelope(ctx, t, conn) // snapshot

	reqPayload, err := json.Marshal(protocol.DiffRequest{BuildingID: "b_abc"})
	require.NoError(t, err)
	req, err := json.Marshal(protocol.Envelope{Type: protocol.TypeDiffRequest, Payload: reqPayload})
	require.NoError(t, err)
	require.NoError(t, conn.Write(ctx, websocket.MessageText, req))

	env := readEnvelope(ctx, t, conn)
	assert.Equal(t, protocol.TypeDiffResponse, env.Type)
	assert.Greater(t, env.Seq, uint64(0))

	var diff protocol.DiffResponse
	require.NoError(t, json.Unmarshal(env.Payload, &diff))
	assert.Equal(t, "b_abc", diff.BuildingID)
	assert.Equal(t, "main.go", diff.Path)
	assert.Contains(t, diff.Preview, "package main")
}

func TestDiffRequestUnknownBuildingAndMissingFile(t *testing.T) {
	root := t.TempDir()
	snap := protocol.CitySnapshot{
		Buildings: []protocol.SnapshotBuilding{
			{ID: "b_missing", Path: "gone.go", Language: "go", Tier: "house"},
			{ID: "b_nopath", Language: "ts", Tier: "house"},
		},
	}
	srv := startServer(t, Options{Port: 0, Snapshot: snap, Root: root})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	_ = readEnvelope(ctx, t, conn)

	writeDiff := func(id string) protocol.DiffResponse {
		t.Helper()
		reqPayload, err := json.Marshal(protocol.DiffRequest{BuildingID: id})
		require.NoError(t, err)
		req, err := json.Marshal(protocol.Envelope{Type: protocol.TypeDiffRequest, Payload: reqPayload})
		require.NoError(t, err)
		require.NoError(t, conn.Write(ctx, websocket.MessageText, req))
		env := readEnvelope(ctx, t, conn)
		require.Equal(t, protocol.TypeDiffResponse, env.Type)
		var diff protocol.DiffResponse
		require.NoError(t, json.Unmarshal(env.Payload, &diff))
		return diff
	}

	unknown := writeDiff("b_nope")
	assert.Equal(t, "b_nope", unknown.BuildingID)
	assert.Empty(t, unknown.Preview)

	missing := writeDiff("b_missing")
	assert.Equal(t, "gone.go", missing.Path)
	assert.Empty(t, missing.Preview)

	nopath := writeDiff("b_nopath")
	assert.Equal(t, "b_nopath", nopath.BuildingID)
}

func TestWebSocketIgnoresMalformedClientMessages(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	_ = readEnvelope(ctx, t, conn)

	require.NoError(t, conn.Write(ctx, websocket.MessageText, []byte("not-json")))
	require.NoError(t, conn.Write(ctx, websocket.MessageText, []byte(`{"type":"agent.idle"}`)))
	require.NoError(t, conn.Write(ctx, websocket.MessageText, []byte(`{"type":"diff.request","payload":"bad"}`)))

	payload, err := json.Marshal(protocol.BuildingUpdated{BuildingID: "b_abc", Language: "go", Tier: "house"})
	require.NoError(t, err)
	require.NoError(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: payload}))
	env := readEnvelope(ctx, t, conn)
	assert.Equal(t, protocol.TypeBuildingUpdated, env.Type)
}

func TestWebSocketAllowsEmptyOrigin(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, "ws://"+srv.Addr()+"/ws", nil)
	require.NoError(t, err)
	if resp != nil && resp.Body != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	env := readEnvelope(ctx, t, conn)
	assert.Equal(t, protocol.TypeCitySnapshot, env.Type)
}

func startServer(t *testing.T, opts Options) *Server {
	t.Helper()
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	srv, err := Listen(opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func originFor(srv *Server) string {
	return "http://" + srv.Addr()
}

func dialWS(ctx context.Context, t *testing.T, srv *Server, origin string) *websocket.Conn {
	t.Helper()
	u := "ws://" + srv.Addr() + "/ws"
	conn, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{origin}},
	})
	require.NoError(t, err)
	if resp != nil && resp.Body != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return conn
}

func readEnvelope(ctx context.Context, t *testing.T, conn *websocket.Conn) protocol.Envelope {
	t.Helper()
	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	var env protocol.Envelope
	require.NoError(t, json.Unmarshal(data, &env))
	return env
}

func atoiPort(t *testing.T, port string) int {
	t.Helper()
	n := 0
	for _, c := range port {
		n = n*10 + int(c-'0')
	}
	return n
}
