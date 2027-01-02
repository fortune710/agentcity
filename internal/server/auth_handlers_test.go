package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// githubStub knows one access token.
type githubStub struct{ err error }

func (g githubStub) CheckToken(_ context.Context, token string) (GitHubProfile, error) {
	if g.err != nil {
		return GitHubProfile{}, g.err
	}
	if token != "gho_ours" {
		return GitHubProfile{}, ErrNotOurToken
	}
	return GitHubProfile{ID: 7, Username: "octocat", AvatarURL: "https://avatars.example/7"}, nil
}

// accounts keeps the hashes of signed-in devices.
type accounts struct {
	hashes map[string]bool
	err    error
}

func (a *accounts) UpsertGitHubUser(_ context.Context, p GitHubProfile) (*User, error) {
	return &User{ID: "usr_new", Username: p.Username, AvatarURL: p.AvatarURL}, a.err
}

func (a *accounts) AddDeviceToken(_ context.Context, _, hash string) error {
	a.hashes[hash] = true
	return a.err
}

func (a *accounts) RevokeDeviceToken(_ context.Context, _, hash string) error {
	if a.err == nil {
		delete(a.hashes, hash)
	}
	return a.err
}

func signInDeps() (Deps, *accounts) {
	deps, _, _ := cityOf(VisibilityPrivate)
	store := &accounts{hashes: map[string]bool{}}
	deps.Accounts, deps.GitHub, deps.GitHubClientID = store, githubStub{}, "client-1"
	return deps, store
}

func send(h http.Handler, method, target, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTheClientIDIsPublic(t *testing.T) {
	deps, _ := signInDeps()
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/auth/github/config")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"clientId":"client-1"}`, rec.Body.String())
}

func TestAGitHubTokenOfOurAppBecomesASession(t *testing.T) {
	deps, store := signInDeps()
	core, logs := testDeps()
	deps.Log = core.Log
	h := NewHandler(deps)

	rec := send(h, http.MethodPost, "/v1/auth/github/exchange", `{"accessToken":"gho_ours"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var answer struct {
		Token string `json:"token"`
		User  struct{ ID, Username, AvatarURL string }
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &answer))
	assert.Equal(t, "octocat", answer.User.Username)
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, answer.Token)
	assert.Equal(t, map[string]bool{HashToken(testSecret, answer.Token): true}, store.hashes, "only a hash is kept")

	again := send(h, http.MethodPost, "/v1/auth/github/exchange", `{"accessToken":"gho_ours"}`)
	assert.NotContains(t, again.Body.String(), answer.Token, "every sign-in has its own token")

	done := logs.FilterMessage("auth.device_exchanged").All()
	require.NotEmpty(t, done)
	assert.Equal(t, "usr_new", done[0].ContextMap()["user_id"])
	for _, entry := range logs.All() {
		assert.NotContains(t, fmt.Sprint(entry.ContextMap()), "gho_ours")
		assert.NotContains(t, fmt.Sprint(entry.ContextMap()), answer.Token)
	}
}

func TestSignInRefusesWhatItCannotTrust(t *testing.T) {
	deps, store := signInDeps()
	h := NewHandler(deps)
	for body, want := range map[string]int{
		`{"accessToken":"gho_from_another_app"}`: http.StatusUnauthorized,
		`{"accessToken":""}`:                     http.StatusBadRequest,
		`{}`:                                     http.StatusBadRequest,
		`[`:                                      http.StatusBadRequest,
		`{"accessToken":"` + strings.Repeat("a", 300) + `"}`: http.StatusBadRequest,
	} {
		assert.Equal(t, want, send(h, http.MethodPost, "/v1/auth/github/exchange", body).Code, body)
	}
	assert.Empty(t, store.hashes)

	deps.GitHub = githubStub{err: errors.New("api.github.com is down")}
	rec := send(NewHandler(deps), http.MethodPost, "/v1/auth/github/exchange", `{"accessToken":"gho_ours"}`)
	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.NotContains(t, rec.Body.String(), "down")

	deps.GitHub, store.err = githubStub{}, errors.New("write failed")
	rec = send(NewHandler(deps), http.MethodPost, "/v1/auth/github/exchange", `{"accessToken":"gho_ours"}`)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "token")
}

func TestSigningOutRevokesOnlyThatToken(t *testing.T) {
	deps, store := signInDeps()
	store.hashes[HashToken(testSecret, "owner-token")] = true
	store.hashes[HashToken(testSecret, "other-device")] = true
	h := NewHandler(deps)

	rec := serve(h, http.MethodPost, "/v1/auth/logout", as("owner-token")...)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, map[string]bool{HashToken(testSecret, "other-device"): true}, store.hashes)

	for _, headers := range [][]string{nil, as("made-up")} {
		assert.Equal(t, http.StatusUnauthorized, serve(h, http.MethodPost, "/v1/auth/logout", headers...).Code)
	}
	store.err = errors.New("write failed")
	assert.Equal(t, http.StatusInternalServerError,
		serve(h, http.MethodPost, "/v1/auth/logout", as("owner-token")...).Code)
}

func TestCheckingATokenAsksGitHubAsOurApp(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "client-1", id)
		assert.Equal(t, "app-secret", secret)
		assert.Equal(t, "/applications/client-1/token", r.URL.Path)
		var body struct {
			AccessToken string `json:"access_token"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		switch body.AccessToken {
		case "gho_ours":
			_, _ = fmt.Fprint(w, `{"user":{"id":7,"login":"octocat","avatar_url":"https://a/7"}}`)
		case "gho_theirs":
			w.WriteHeader(http.StatusNotFound)
		case "nonsense":
			w.WriteHeader(http.StatusUnprocessableEntity)
		case "empty":
			_, _ = fmt.Fprint(w, `{}`)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer api.Close()
	github := &GitHubApp{ClientID: "client-1", ClientSecret: "app-secret", APIURL: api.URL}
	ctx := context.Background()

	profile, err := github.CheckToken(ctx, "gho_ours")
	require.NoError(t, err)
	assert.Equal(t, GitHubProfile{ID: 7, Username: "octocat", AvatarURL: "https://a/7"}, profile)
	for _, token := range []string{"gho_theirs", "nonsense"} {
		_, err = github.CheckToken(ctx, token)
		require.ErrorIs(t, err, ErrNotOurToken)
	}
	for _, token := range []string{"empty", "boom"} {
		_, err = github.CheckToken(ctx, token)
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrNotOurToken)
		assert.NotContains(t, err.Error(), "app-secret")
	}
	api.Close()
	_, err = github.CheckToken(ctx, "gho_ours")
	require.Error(t, err)
}

func TestSigningInIsLimitedMoreTightly(t *testing.T) {
	deps, _ := signInDeps()
	asked := &counting{wait: time.Second}
	deps.SignIns = asked
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/github/exchange", strings.NewReader(`{"accessToken":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	NewHandler(deps).ServeHTTP(rec, req)
	// Every attempt asks GitHub as our app, whose quota is shared by everyone.
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, []string{"signin:192.0.2.1"}, asked.keys)
}

func (a *accounts) AddWebSession(_ context.Context, _, hash string, expires time.Time) error {
	a.hashes[hash] = expires.After(time.Now())
	return a.err
}
