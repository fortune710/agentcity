package logging_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

func fakeProjectToken() string { return "phc" + "_test_project_token" }
func fakePersonalKey() string  { return "phx" + "_personal_should_reject" }

func TestOTLPShipsWhenEnabledWithProjectToken(t *testing.T) {
	var hits atomic.Int32
	var gotAuth atomic.Value
	var gotPath atomic.Value
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotAuth.Store(r.Header.Get("Authorization"))
		gotPath.Store(r.URL.Path)
		b, _ := io.ReadAll(r.Body)
		body.Store(b)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	token := fakeProjectToken()
	inst, err := logging.New(logging.Options{
		Level:         "info",
		LogDir:        t.TempDir(),
		CLIVersion:    "dev",
		ShipToPostHog: true,
		PostHogToken:  token,
		PostHogHost:   srv.URL,
	})
	require.NoError(t, err)

	inst.Logger.Info("ship me", zap.String("event", "scanner.completed"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, inst.Shutdown(ctx))

	require.GreaterOrEqual(t, hits.Load(), int32(1))
	assert.Equal(t, "Bearer "+token, gotAuth.Load())
	assert.Equal(t, "/i/v1/logs", gotPath.Load())
	payload, _ := body.Load().([]byte)
	assert.NotEmpty(t, payload)
	assert.Contains(t, string(payload), "agentcity-cli")
}

func TestOTLPNoopWhenShipDisabled(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	inst, err := logging.New(logging.Options{
		Level:         "info",
		LogDir:        t.TempDir(),
		ShipToPostHog: false,
		PostHogToken:  fakeProjectToken(),
		PostHogHost:   srv.URL,
	})
	require.NoError(t, err)
	inst.Logger.Info("local only")
	require.NoError(t, inst.Shutdown(context.Background()))
	assert.Equal(t, int32(0), hits.Load())
}

func TestOTLPNoopWithoutToken(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("AGENTCITY_POSTHOG_TOKEN", "")
	inst, err := logging.New(logging.Options{
		Level:         "info",
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogHost:   srv.URL,
	})
	require.NoError(t, err)
	inst.Logger.Info("no token")
	require.NoError(t, inst.Shutdown(context.Background()))
	assert.Equal(t, int32(0), hits.Load())
}

func TestOTLPHonorsConfiguredLevel(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	inst, err := logging.New(logging.Options{
		Level:         "error",
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  fakeProjectToken(),
		PostHogHost:   srv.URL,
	})
	require.NoError(t, err)
	inst.Logger.Info("should not ship")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, inst.Shutdown(ctx))
	assert.Equal(t, int32(0), hits.Load())
}

func TestOTLPRejectsNonHTTPSRemoteHost(t *testing.T) {
	_, err := logging.New(logging.Options{
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  fakeProjectToken(),
		PostHogHost:   "http://example.com",
	})
	require.Error(t, err)
}

func TestOTLPRejectsPersonalAPIKey(t *testing.T) {
	_, err := logging.New(logging.Options{
		Level:         "info",
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  fakePersonalKey(),
		PostHogHost:   "https://us.i.posthog.com",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "phc_")
}

func TestResolvePostHogConfigFromEnv(t *testing.T) {
	t.Setenv("AGENTCITY_POSTHOG_TOKEN", fakeProjectToken())
	t.Setenv("AGENTCITY_POSTHOG_HOST", "https://eu.i.posthog.com")
	token, host := logging.ResolvePostHogConfig("", "")
	assert.Equal(t, fakeProjectToken(), token)
	assert.Equal(t, "https://eu.i.posthog.com", host)

	t.Setenv("AGENTCITY_POSTHOG_HOST", "")
	_, host = logging.ResolvePostHogConfig("", "")
	assert.Equal(t, "https://us.i.posthog.com", host)
}

func TestOTLPRedactsSecretsInShippedPayload(t *testing.T) {
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body.Store(b)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	inst, err := logging.New(logging.Options{
		Level:         "info",
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  fakeProjectToken(),
		PostHogHost:   srv.URL,
	})
	require.NoError(t, err)
	inst.Logger.Info("token "+"phc"+"_must_not_ship", zap.String("github", "ghp"+"_leaked"))
	require.NoError(t, inst.Shutdown(context.Background()))

	payload, _ := body.Load().([]byte)
	require.NotEmpty(t, payload)
	assert.NotContains(t, string(payload), "phc"+"_must_not_ship")
	assert.NotContains(t, string(payload), "ghp"+"_leaked")
}

func TestEmbeddedTokenUsedWhenEnvUnset(t *testing.T) {
	t.Setenv("AGENTCITY_POSTHOG_TOKEN", "")
	t.Setenv("AGENTCITY_POSTHOG_HOST", "")
	logging.SetEmbeddedPostHogTokenForTest(fakeProjectToken())
	t.Cleanup(func() { logging.SetEmbeddedPostHogTokenForTest("") })
	token, host := logging.ResolvePostHogConfig("", "")
	assert.Equal(t, fakeProjectToken(), token)
	assert.Equal(t, "https://us.i.posthog.com", host)
}
