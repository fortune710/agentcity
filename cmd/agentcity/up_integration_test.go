package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/protocol"
)

type syncBuffer struct {
	mu sync.Mutex
	b  []byte
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b = append(s.b, p...)
	return len(p), nil
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.b)
}

func TestUpServesHealthAndSnapshot(t *testing.T) {
	root := t.TempDir()
	_, err := city.Init(root, city.Options{Name: "LiveCity"})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stdout := &syncBuffer{}
	errCh := make(chan error, 1)
	go func() {
		cmd := NewRootCmd(stdout, &syncBuffer{})
		cmd.SetContext(ctx)
		cmd.SetArgs([]string{"up", root, "--port", "0", "--host", "127.0.0.1"})
		errCh <- cmd.Execute()
	}()

	url := waitForUpURL(t, stdout, 8*time.Second)
	healthResp, err := http.Get(url + "/healthz") //nolint:gosec
	require.NoError(t, err)
	defer func() { _ = healthResp.Body.Close() }()
	assert.Equal(t, http.StatusOK, healthResp.StatusCode)

	wsURL := "ws" + url[len("http"):] + "/ws"
	conn, wsHTTP, err := websocket.Dial(ctx, wsURL, nil)
	require.NoError(t, err)
	if wsHTTP != nil && wsHTTP.Body != nil {
		_ = wsHTTP.Body.Close()
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	var env protocol.Envelope
	require.NoError(t, json.Unmarshal(data, &env))
	assert.Equal(t, protocol.TypeCitySnapshot, env.Type)

	_ = conn.Close(websocket.StatusNormalClosure, "")
	cancel()
	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("up did not shut down")
	}
}

func TestUpAllExposesCitiesAPI(t *testing.T) {
	home := t.TempDir()
	a := filepath.Join(home, "a")
	b := filepath.Join(home, "b")
	require.NoError(t, os.MkdirAll(a, 0o750))
	require.NoError(t, os.MkdirAll(b, 0o750))
	_, err := city.Init(a, city.Options{Name: "CityA"})
	require.NoError(t, err)
	_, err = city.Init(b, city.Options{Name: "CityB"})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stdout := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		cmd := NewRootCmd(stdout, &syncBuffer{})
		cmd.SetContext(ctx)
		cmd.SetArgs([]string{"up", "--all", "--roots", home, "--port", "0"})
		done <- cmd.Execute()
	}()

	url := waitForUpURL(t, stdout, 8*time.Second)
	resp, err := http.Get(url + "/api/cities") //nolint:gosec
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var cities []map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&cities))
	assert.GreaterOrEqual(t, len(cities), 2)
	cancel()
	// A command that is still running would race with the next test's.
	require.NoError(t, <-done)
}

func waitForUpURL(t *testing.T, stdout *syncBuffer, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out := stdout.String()
		if i := indexServingURL(out); i >= 0 {
			return extractURL(out[i:])
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for up URL; stdout=%q", stdout.String())
	return ""
}

func indexServingURL(s string) int {
	for _, prefix := range []string{"http://127.0.0.1:", "http://localhost:"} {
		if i := indexOf(s, prefix); i >= 0 {
			return i
		}
	}
	return -1
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func extractURL(s string) string {
	end := 0
	for end < len(s) {
		c := s[end]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			break
		}
		end++
	}
	return s[:end]
}
