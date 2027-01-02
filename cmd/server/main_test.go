package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func environment(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestAMissingSettingIsReportedAndFails(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), nil, environment(nil), &out, &errOut)
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut.String(), "MONGODB_URI")
}

func TestAStartFailureIsLoggedOnce(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), nil, environment(map[string]string{
		"MONGODB_URI": "not-a-uri-with-hunter2", "REDIS_URL": "redis://127.0.0.1:1",
		"SESSION_TOKEN_SECRET":   "a-secret-of-at-least-32-characters",
		"GITHUB_OAUTH_CLIENT_ID": "id", "GITHUB_OAUTH_CLIENT_SECRET": "app-secret",
	}), &out, &errOut)
	assert.Equal(t, 1, code)
	assert.Contains(t, out.String(), `"msg":"server.failed"`)
	assert.Contains(t, out.String(), `"service":"agentcity-server"`)
	assert.NotContains(t, out.String()+errOut.String(), "hunter2")
}

func TestHealthcheckFollowsTheServer(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	check := func() int {
		var out, errOut bytes.Buffer
		return run(context.Background(), []string{"--healthcheck"}, environment(map[string]string{"PORT": port}), &out, &errOut)
	}
	assert.Equal(t, 0, check())
	status = http.StatusServiceUnavailable
	assert.Equal(t, 1, check())
	var out, errOut bytes.Buffer
	assert.Equal(t, 1, run(context.Background(), []string{"--healthcheck"},
		environment(map[string]string{"PORT": strconv.Itoa(-1)}), &out, &errOut))
}
