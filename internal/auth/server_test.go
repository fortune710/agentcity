package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeHost(t *testing.T) {
	for raw, want := range map[string]string{
		"https://City.Example.com/":  "https://city.example.com",
		"city.example.com":           "https://city.example.com",
		"city.example.com:8443":      "https://city.example.com:8443",
		"http://127.0.0.1:8080":      "http://127.0.0.1:8080",
		"http://localhost:8080/":     "http://localhost:8080",
		"http://[::1]:8080":          "http://[::1]:8080",
		" https://city.example.com ": "https://city.example.com",
	} {
		got, err := NormalizeHost(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got, raw)
	}
	for _, raw := range []string{
		"", "http://city.example.com", "ftp://city.example.com", "https://", "https://user:pw@city.example.com",
		"https://city.example.com/api", "https://city.example.com?x=1", "https://city.example.com#x", "ht tp://x",
	} {
		_, err := NormalizeHost(raw)
		assert.Error(t, err, raw)
		if err != nil {
			assert.NotContains(t, err.Error(), "pw@", raw)
		}
	}
}

func TestServerCallsCarryTheClientAndReportRefusals(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.Path+" "+string(body)+" "+r.Header.Get("Authorization"))
		assert.Equal(t, "1.2.3", r.Header.Get("X-AgentCity-Version"))
		assert.Equal(t, "login", r.Header.Get("X-AgentCity-Command"))
		assert.NotEmpty(t, r.Header.Get("X-Request-Id"))
		switch r.URL.Path {
		case "/v1/auth/github/config":
			_, _ = w.Write([]byte(`{"clientId":"client-1"}`))
		case "/v1/auth/github/exchange":
			_, _ = w.Write([]byte(`{"token":"session-secret","user":{"username":"octocat"}}`))
		case "/v1/auth/logout":
			if r.Header.Get("Authorization") != "Bearer session-secret" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"sign in with agentcity login"}}`))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	api := &Server{Host: srv.URL, Header: http.Header{
		"X-Agentcity-Version": {"1.2.3"}, "X-Agentcity-Command": {"login"},
	}}
	ctx := context.Background()

	id, err := api.ClientID(ctx)
	require.NoError(t, err)
	assert.Equal(t, "client-1", id)
	session, err := api.Exchange(ctx, "gho_token")
	require.NoError(t, err)
	assert.Equal(t, Credential{Token: "session-secret", Username: "octocat"}, session)
	require.NoError(t, api.Logout(ctx, "session-secret"))
	assert.Equal(t, []string{
		"GET /v1/auth/github/config  ",
		`POST /v1/auth/github/exchange {"accessToken":"gho_token"} `,
		"POST /v1/auth/logout  Bearer session-secret",
	}, seen)

	err = api.Logout(ctx, "stale")
	require.ErrorIs(t, err, ErrUnauthorized)
	require.ErrorContains(t, err, "sign in with agentcity login")
	assert.NotContains(t, err.Error(), "stale")
}

func TestServerFailuresAreExplainedWithoutSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/auth/github/config":
			_, _ = w.Write([]byte(`{}`))
		case "/v1/auth/github/exchange":
			_, _ = w.Write([]byte(`<html>`))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	api := &Server{Host: srv.URL}
	ctx := context.Background()
	_, err := api.ClientID(ctx)
	require.ErrorContains(t, err, "not an AgentCity server")
	_, err = api.Exchange(ctx, "gho_token")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "gho_token")
	require.ErrorContains(t, api.Logout(ctx, "t"), "502")
	srv.Close()
	require.Error(t, api.Logout(ctx, "t"))
}

func TestTheServerIsNeverFollowedElsewhere(t *testing.T) {
	var followed bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer elsewhere.Close()
	srv := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	_, err := (&Server{Host: srv.URL}).Exchange(context.Background(), "gho_token")
	require.Error(t, err)
	assert.False(t, followed, "a token must go only where the user said")
}

func TestAServersUsernameCannotDriveTheTerminal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"token":"t","user":{"username":"oct\u001b]0;owned\u0007\u202ecat"}}`))
	}))
	defer srv.Close()
	session, err := (&Server{Host: srv.URL}).Exchange(context.Background(), "gho")
	require.NoError(t, err)
	assert.Equal(t, "oct]0;ownedcat", session.Username)
}
