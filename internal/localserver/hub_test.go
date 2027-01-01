package localserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/protocol"
)

func TestBroadcastSeqIsStrictlyIncreasing(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	conn := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	snap := readEnvelope(ctx, t, conn)

	payload, err := json.Marshal(protocol.BuildingUpdated{
		BuildingID: "b_abc", OldLoc: 10, NewLoc: 20, DeltaLoc: 10, Language: "go", Tier: "house",
	})
	require.NoError(t, err)
	require.NoError(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: payload}))
	require.NoError(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: payload}))

	first := readEnvelope(ctx, t, conn)
	second := readEnvelope(ctx, t, conn)
	assert.Equal(t, protocol.TypeBuildingUpdated, first.Type)
	assert.Greater(t, first.Seq, snap.Seq)
	assert.Greater(t, second.Seq, first.Seq)
}

func TestHubSurvivesTwentyConcurrentClients(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	const n = 20
	conns := make([]*websocket.Conn, n)
	for i := 0; i < n; i++ {
		conns[i] = dialWS(ctx, t, srv, originFor(srv))
		_ = readEnvelope(ctx, t, conns[i])
	}
	t.Cleanup(func() {
		for _, c := range conns {
			_ = c.Close(websocket.StatusNormalClosure, "")
		}
	})

	payload, err := json.Marshal(protocol.BuildingUpdated{
		BuildingID: "b_abc", OldLoc: 1, NewLoc: 2, DeltaLoc: 1, Language: "go", Tier: "house",
	})
	require.NoError(t, err)

	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(conn *websocket.Conn) {
			defer wg.Done()
			_, data, err := conn.Read(ctx)
			if err != nil {
				errCh <- err
				return
			}
			var env protocol.Envelope
			if err := json.Unmarshal(data, &env); err != nil {
				errCh <- err
				return
			}
			if env.Type != protocol.TypeBuildingUpdated || env.Seq == 0 {
				errCh <- assert.AnError
			}
		}(conns[i])
	}

	require.NoError(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: payload}))
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}
}

func TestPreviewTruncatesLargeFilesAndWorksWithoutRoot(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("a", 5000)
	require.NoError(t, os.WriteFile(filepath.Join(root, "big.go"), []byte(big), 0o600))

	hub := NewHub(protocol.CitySnapshot{
		Buildings: []protocol.SnapshotBuilding{
			{ID: "b_big", Path: "big.go", Language: "go", Tier: "tower"},
			{ID: "b_stub", Path: "stub.go", Language: "go", Tier: "house"},
		},
	}, root)
	got := hub.preview("b_big")
	assert.Len(t, got.Preview, 4096)

	stubHub := NewHub(protocol.CitySnapshot{
		Buildings: []protocol.SnapshotBuilding{{ID: "b_stub", Path: "stub.go"}},
	}, "")
	stub := stubHub.preview("b_stub")
	assert.Equal(t, "stub.go", stub.Preview)
}

func TestSlowClientDoesNotBlockBroadcast(t *testing.T) {
	hub := NewHub(protocol.CitySnapshot{Name: "demo"}, "")
	slow := &client{send: make(chan []byte, sendBuffer)}
	fast := &client{send: make(chan []byte, sendBuffer)}
	hub.mu.Lock()
	hub.clients[slow] = struct{}{}
	hub.clients[fast] = struct{}{}
	hub.mu.Unlock()
	t.Cleanup(func() {
		hub.mu.Lock()
		hub.drop(slow)
		hub.drop(fast)
		hub.mu.Unlock()
	})

	for i := 0; i < sendBuffer+4; i++ {
		_ = hub.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: json.RawMessage(`{}`)})
		select {
		case <-fast.send:
		case <-time.After(time.Second):
			t.Fatal("fast client did not receive broadcast")
		}
	}

	done := make(chan struct{})
	go func() {
		_ = hub.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: json.RawMessage(`{}`)})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("broadcast blocked on slow client")
	}
}

func TestReconnectReceivesMostRecentlyBroadcastSnapshot(t *testing.T) {
	srv := startServer(t, Options{Port: 0, Snapshot: protocol.CitySnapshot{Name: "old"}})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	first := dialWS(ctx, t, srv, originFor(srv))
	_ = readEnvelope(ctx, t, first)
	newSnapshot := protocol.CitySnapshot{Name: "new", Buildings: []protocol.SnapshotBuilding{{ID: "b_new", Path: "new.go"}}}
	payload, err := json.Marshal(newSnapshot)
	require.NoError(t, err)
	require.NoError(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: payload}))
	broadcast := readEnvelope(ctx, t, first)
	require.NoError(t, first.Close(websocket.StatusNormalClosure, ""))
	second := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = second.Close(websocket.StatusNormalClosure, "") }()
	reconnected := readEnvelope(ctx, t, second)
	var got protocol.CitySnapshot
	require.NoError(t, json.Unmarshal(reconnected.Payload, &got))
	assert.Equal(t, newSnapshot, got)
	assert.Greater(t, reconnected.SnapshotSeq, broadcast.Seq)
}

func TestInvalidSnapshotDoesNotReplaceCurrentState(t *testing.T) {
	hub := NewHub(protocol.CitySnapshot{Name: "valid"}, "")
	for _, payload := range []string{`null`, `{"buildings":false}`, `{`} {
		require.Error(t, hub.Broadcast(protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: json.RawMessage(payload)}))
	}
	assert.Equal(t, "valid", hub.snapshot.Name)
	assert.Zero(t, hub.seq)
}

func TestReplyDiffAfterClientDropDoesNotSend(t *testing.T) {
	hub := NewHub(protocol.CitySnapshot{Name: "demo"}, "")
	client := &client{send: make(chan []byte, 1)}
	hub.mu.Lock()
	hub.clients[client] = struct{}{}
	hub.drop(client)
	hub.mu.Unlock()
	request := []byte(`{"type":"diff.request","payload":{"buildingId":"b_a"}}`)
	require.NotPanics(t, func() { hub.replyDiff(client, request) })
	assert.Zero(t, hub.seq)
}

func TestPreviewWhileSnapshotsUpdate(t *testing.T) {
	hub := NewHub(protocol.CitySnapshot{Buildings: []protocol.SnapshotBuilding{{ID: "b_a", Path: "a.go"}}}, "")
	payload := json.RawMessage(`{"buildings":[{"id":"b_b","path":"b.go","language":"go","tier":"house"}]}`)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = hub.Broadcast(protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: payload})
		}
	}()
	for i := 0; i < 100; i++ {
		_ = hub.preview("b_b")
	}
	wg.Wait()
	assert.Equal(t, "b.go", hub.preview("b_b").Path)
}

// A browser that stops keeping up must find out, so that it reconnects.
func TestAClientThatFallsBehindIsDisconnected(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn := dialWS(ctx, t, srv, originFor(srv))
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(-1)
	_ = readEnvelope(ctx, t, conn)

	// Large messages fill the socket while the client is not reading.
	payload, err := json.Marshal(strings.Repeat("x", 1<<20))
	require.NoError(t, err)
	for range 200 {
		require.NoError(t, srv.Broadcast(protocol.Envelope{Type: protocol.TypeBuildingUpdated, Payload: payload}))
	}
	for {
		if _, _, err = conn.Read(ctx); err != nil {
			break
		}
	}
	require.NotErrorIs(t, err, context.DeadlineExceeded)
}

// A service is killed if it takes too long to stop.
func TestSilentClientsDoNotHoldUpShutdown(t *testing.T) {
	srv := startServer(t, Options{Port: 0})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for range 4 {
		conn := dialWS(ctx, t, srv, originFor(srv))
		t.Cleanup(func() { _ = conn.CloseNow() })
		_ = readEnvelope(ctx, t, conn)
	}
	start := time.Now()
	_ = srv.Close()
	assert.Less(t, time.Since(start), 4*time.Second)
}
