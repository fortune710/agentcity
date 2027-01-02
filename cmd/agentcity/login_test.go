package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/auth"
	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

func noPause(ctx context.Context, _ time.Duration) error { return ctx.Err() }

// fakeCloud is a sync server and the GitHub that it trusts, in one.
type fakeCloud struct {
	url     string
	revoked []string
	tokens  int
}

func newCloud(t *testing.T) *fakeCloud {
	t.Helper()
	cloud := &fakeCloud{}
	mux := http.NewServeMux()
	reply := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
	}
	mux.HandleFunc("GET /v1/auth/github/config", reply(`{"clientId":"client-1"}`))
	mux.HandleFunc("POST /login/device/code", reply(`{"device_code":"device-secret","user_code":"WDJB-MJHT",`+
		`"verification_uri":"https://github.com/login/device","expires_in":900,"interval":0}`))
	mux.HandleFunc("POST /login/oauth/access_token", reply(`{"access_token":"gho_secret"}`))
	mux.HandleFunc("POST /v1/auth/github/exchange", func(w http.ResponseWriter, _ *http.Request) {
		cloud.tokens++
		_, _ = fmt.Fprintf(w, `{"token":"session-%d","user":{"username":"octocat"}}`, cloud.tokens)
	})
	mux.HandleFunc("POST /v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		cloud.revoked = append(cloud.revoked, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cloud.url = srv.URL
	previous, wait := githubURL, devicePause
	githubURL, devicePause = srv.URL, noPause
	t.Cleanup(func() { githubURL, devicePause = previous, wait })
	return cloud
}

func isolateAuth(t *testing.T) (home string, logs *observer.ObservedLogs) {
	t.Helper()
	home = isolateCLI(t)
	t.Setenv("AGENTCITY_SERVER", "")
	keyring.MockInit()
	core, logs := observer.New(zap.DebugLevel)
	logging.SetDefault(zap.New(core))
	return home, logs
}

func stored(t *testing.T, home, host string) (auth.Credential, error) {
	t.Helper()
	return auth.NewTokenStore(filepath.Join(home, ".config", "agentcity")).Load(host)
}

func TestLoginThenLogout(t *testing.T) {
	home, logs := isolateAuth(t)
	cloud := newCloud(t)

	out, err := execute(t, "login", "--host", cloud.url)
	require.NoError(t, err)
	assert.Contains(t, out, "https://github.com/login/device")
	assert.Contains(t, out, "WDJB-MJHT")
	assert.Contains(t, out, "Signed in to "+cloud.url+" as octocat")
	assert.Contains(t, out, "keychain")
	assert.NotContains(t, out, "session-1")
	session, err := stored(t, home, cloud.url)
	require.NoError(t, err)
	assert.Equal(t, auth.Credential{Token: "session-1", Username: "octocat"}, session)
	cfg, err := config.Load(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.Equal(t, cloud.url, cfg.Server)

	// Signing in again needs no --host, and leaves no old session behind.
	_, err = execute(t, "login")
	require.NoError(t, err)
	assert.Equal(t, []string{"session-1"}, cloud.revoked)

	out, err = execute(t, "logout")
	require.NoError(t, err)
	assert.Contains(t, out, "Signed out of "+cloud.url)
	assert.Equal(t, []string{"session-1", "session-2"}, cloud.revoked)
	_, err = stored(t, home, cloud.url)
	require.ErrorIs(t, err, auth.ErrNoCredential)

	out, err = execute(t, "logout")
	require.NoError(t, err)
	assert.Contains(t, out, "Not signed in to "+cloud.url)

	for _, event := range []string{"auth.device_flow_started", "auth.device_exchanged", "auth.token_revoked"} {
		assert.NotEmpty(t, logs.FilterMessage(event).All(), event)
	}
	for _, entry := range logs.All() {
		for _, secret := range []string{"WDJB-MJHT", "device-secret", "gho_secret", "session-1", "session-2"} {
			assert.NotContains(t, fmt.Sprint(entry.Message, entry.ContextMap()), secret)
		}
	}
}

func TestLogoutSignsThisMachineOutEvenWhenTheServerIsGone(t *testing.T) {
	home, _ := isolateAuth(t)
	store := auth.NewTokenStore(filepath.Join(home, ".config", "agentcity"))
	const host = "http://127.0.0.1:1"
	_, err := store.Save(host, auth.Credential{Token: "session-9"})
	require.NoError(t, err)

	out, err := execute(t, "logout", "--host", host)
	require.NoError(t, err)
	assert.Contains(t, out, "could not be reached")
	assert.NotContains(t, out, "session-9")
	_, err = stored(t, home, host)
	require.ErrorIs(t, err, auth.ErrNoCredential)
}

func TestLoginSaysWhatIsMissing(t *testing.T) {
	isolateAuth(t)
	_, err := execute(t, "login")
	require.ErrorContains(t, err, "--host")
	_, err = execute(t, "logout")
	require.ErrorContains(t, err, "--host")
	_, err = execute(t, "login", "--host", "http://city.example.com")
	require.ErrorContains(t, err, "https")
	t.Setenv("AGENTCITY_SERVER", "http://127.0.0.1:1")
	_, err = execute(t, "login")
	require.ErrorContains(t, err, "127.0.0.1:1")
}

func TestLoginDoesNotKeepASettingMeantForOneRun(t *testing.T) {
	home, _ := isolateAuth(t)
	cloud := newCloud(t)
	t.Setenv("AGENTCITY_HOST", "0.0.0.0")
	t.Setenv("AGENTCITY_PORT", "9999")
	_, err := execute(t, "login", "--host", cloud.url)
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(raw), cloud.url)
	// Kept, these would leave the local server open to the network from then on.
	assert.NotContains(t, string(raw), "0.0.0.0")
	assert.NotContains(t, string(raw), "9999")
}
