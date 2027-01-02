package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestAServiceLogsToItsOutputUnderItsOwnName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body.Store(b)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	var out bytes.Buffer
	inst, err := logging.New(logging.Options{
		Service: "agentcity-server", Output: &out, CLIVersion: "1.2.0",
		ShipToPostHog: true, PostHogToken: fakeProjectToken(), PostHogHost: srv.URL,
	})
	require.NoError(t, err)
	inst.Logger.Info("server.started", zap.String("route", "GET /v1/cities/{id}"))
	require.NoError(t, inst.Shutdown(context.Background()))

	var line map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &line))
	assert.Equal(t, "agentcity-server", line["service"])
	assert.Equal(t, "1.2.0", line["server_version"])
	assert.Equal(t, runtime.GOOS, line["server_os"])
	assert.Equal(t, runtime.GOARCH, line["server_arch"])
	// os, arch and cli_version describe the client, from each request.
	for _, key := range []string{"os", "arch", "cli_version"} {
		assert.NotContains(t, line, key)
	}
	shipped, _ := body.Load().([]byte)
	assert.Contains(t, string(shipped), "agentcity-server")
	assert.NotContains(t, string(shipped), "agentcity-cli")
	assert.Contains(t, string(shipped), "/v1/cities/{id}", "a server's routes are not a person's folders")
	assert.NoDirExists(t, filepath.Join(home, ".config", "agentcity", "logs"))
}
