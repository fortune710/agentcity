package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const site = "https://city.example.com"

// webAccounts knows the sessions that were started.
type webAccounts struct {
	directory
	started *accounts
}

func (a webAccounts) UserByTokenHash(ctx context.Context, hash string) (*User, error) {
	if a.started.hashes[hash] {
		return &User{ID: "usr_owner", Username: "octocat", AvatarURL: "https://avatars.example/7"}, nil
	}
	return a.directory.UserByTokenHash(ctx, hash)
}

// codes is the OAuth app, knowing one code from GitHub.
type codes struct {
	*GitHubApp
	err error
}

func (c codes) ExchangeCode(_ context.Context, code, redirect string) (string, error) {
	switch {
	case c.err != nil:
		return "", c.err
	case code == "good" && redirect == site+"/v1/auth/github/callback":
		return "gho_ours", nil
	}
	return "", ErrNotOurToken
}

func webApp(err error) codes {
	return codes{&GitHubApp{ClientID: "client-1", WebURL: "https://github.example"}, err}
}

func webDeps(visibility string) (Deps, *accounts) {
	deps, _, dir := cityOf(visibility)
	started := &accounts{hashes: map[string]bool{}}
	deps.Users, deps.Accounts, deps.GitHub = webAccounts{dir, started}, started, githubStub{}
	deps.GitHubClientID, deps.PublicURL, deps.Web = "client-1", site, webApp(nil)
	return deps, started
}

func cookieNamed(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// begin starts a website sign-in and returns the state GitHub would send back
// and the cookie that goes with it.
func begin(t *testing.T, h http.Handler, next string) (state, cookie string) {
	t.Helper()
	rec := serve(h, http.MethodGet, "/v1/auth/github/login?next="+url.QueryEscape(next))
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	to, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "https://github.example/login/oauth/authorize", to.Scheme+"://"+to.Host+to.Path)
	assert.Equal(t, "client-1", to.Query().Get("client_id"))
	assert.Equal(t, site+"/v1/auth/github/callback", to.Query().Get("redirect_uri"))
	assert.Empty(t, to.Query().Get("scope"), "only who someone is")
	c := cookieNamed(t, rec, "__Host-agentcity_oauth")
	require.NotNil(t, c)
	assert.True(t, c.HttpOnly && c.Secure && c.SameSite == http.SameSiteLaxMode)
	assert.Equal(t, "/", c.Path) // what a __Host- cookie must say to be kept
	assert.Empty(t, c.Domain)
	return to.Query().Get("state"), c.Name + "=" + c.Value
}

// signInOnTheWeb returns the session cookie of a finished sign-in.
func signInOnTheWeb(t *testing.T, h http.Handler) string {
	t.Helper()
	state, cookie := begin(t, h, "/c/"+testCityID)
	rec := serve(h, http.MethodGet, "/v1/auth/github/callback?code=good&state="+state, "Cookie", cookie)
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	assert.Equal(t, "/c/"+testCityID, rec.Header().Get("Location"))
	session := cookieNamed(t, rec, "__Host-agentcity_session")
	require.NotNil(t, session)
	assert.True(t, session.HttpOnly && session.Secure && session.SameSite == http.SameSiteLaxMode)
	assert.Equal(t, "/", session.Path)
	assert.Empty(t, session.Domain)
	assert.Positive(t, session.MaxAge)
	return session.Name + "=" + session.Value
}

func TestSigningInOnTheWebsite(t *testing.T) {
	deps, started := webDeps(VisibilityPrivate)
	core, logs := testDeps()
	deps.Log = core.Log
	h := NewHandler(deps)

	assert.Equal(t, http.StatusUnauthorized, serve(h, http.MethodGet, "/v1/auth/me").Code)
	session := signInOnTheWeb(t, h)
	token := session[strings.Index(session, "=")+1:]
	assert.Equal(t, map[string]bool{HashToken(testSecret, token): true}, started.hashes)

	rec := serve(h, http.MethodGet, "/v1/auth/me", "Cookie", session)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"username":"octocat","avatarUrl":"https://avatars.example/7"}`, rec.Body.String())
	assert.Equal(t, http.StatusOK,
		serve(h, http.MethodGet, "/v1/cities/"+testCityID+"/head", "Cookie", session).Code)
	require.Len(t, logs.FilterMessage("auth.web_signed_in").All(), 1)
	for _, entry := range logs.All() {
		assert.NotContains(t, entry.ContextMap(), "token")
		assert.NotContains(t, fmt.Sprint(entry.ContextMap()), "code=")
	}

	rec = send(h, http.MethodPost, "/v1/auth/logout", "", "Cookie", session, "Origin", site)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, started.hashes)
	assert.Negative(t, cookieNamed(t, rec, "__Host-agentcity_session").MaxAge)
}

func TestSignInGoesOnlyToACityPage(t *testing.T) {
	deps, _ := webDeps(VisibilityPrivate)
	h := NewHandler(deps)
	for _, next := range []string{
		"", "https://evil.example", "//evil.example", "/c/../../evil", "/c/" + testCityID + "/..", "/\\evil.example",
	} {
		state, cookie := begin(t, h, next)
		rec := serve(h, http.MethodGet, "/v1/auth/github/callback?code=good&state="+state, "Cookie", cookie)
		assert.Equal(t, "/", rec.Header().Get("Location"), next)
	}
}

func TestSignInRefusesWhatItDidNotStart(t *testing.T) {
	deps, started := webDeps(VisibilityPrivate)
	h := NewHandler(deps)
	state, cookie := begin(t, h, "/c/"+testCityID)
	for name, call := range map[string][2]string{
		"no cookie":    {"code=good&state=" + state, ""},
		"other state":  {"code=good&state=forged", cookie},
		"no state":     {"code=good", cookie},
		"empty cookie": {"code=good&state=", "__Host-agentcity_oauth="},
	} {
		rec := serve(h, http.MethodGet, "/v1/auth/github/callback?"+call[0], "Cookie", call[1])
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
	}
	rec := serve(h, http.MethodGet, "/v1/auth/github/callback?error=access_denied&state="+state, "Cookie", cookie)
	assert.Equal(t, "/c/"+testCityID, rec.Header().Get("Location"), "cancelled on GitHub")
	rec = serve(h, http.MethodGet, "/v1/auth/github/callback?code=stolen&state="+state, "Cookie", cookie)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Empty(t, started.hashes)

	deps.Web = webApp(errors.New("github is down"))
	h = NewHandler(deps)
	state, cookie = begin(t, h, "")
	rec = serve(h, http.MethodGet, "/v1/auth/github/callback?code=good&state="+state, "Cookie", cookie)
	assert.Equal(t, http.StatusBadGateway, rec.Code)
}

func TestAnotherSiteCannotUseTheSession(t *testing.T) {
	deps, started := webDeps(VisibilityPrivate)
	h := NewHandler(deps)
	session := signInOnTheWeb(t, h)
	for _, headers := range [][]string{
		{"Cookie", session},
		{"Cookie", session, "Origin", "https://evil.example"},
		{"Cookie", session, "Origin", "https://other.city.example.com"},
	} {
		assert.Equal(t, http.StatusForbidden, send(h, http.MethodPost, "/v1/auth/logout", "", headers...).Code)
	}
	assert.Len(t, started.hashes, 1)
	// A token in a header is not something a browser adds by itself.
	assert.Equal(t, http.StatusNoContent,
		send(h, http.MethodPost, "/v1/auth/logout", "", as("owner-token")...).Code)
}

func TestASignOutThatFailsKeepsTheCookie(t *testing.T) {
	deps, started := webDeps(VisibilityPrivate)
	h := NewHandler(deps)
	session := signInOnTheWeb(t, h)
	started.err = errors.New("the database is down")
	rec := send(h, http.MethodPost, "/v1/auth/logout", "", "Cookie", session, "Origin", site)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Nil(t, cookieNamed(t, rec, "__Host-agentcity_session"), "to try again with")
}

func TestAnEndedSessionLeavesAnAnonymousReader(t *testing.T) {
	deps, _ := webDeps(VisibilityPublic)
	h := NewHandler(deps)
	ended := "__Host-agentcity_session=ended"
	assert.Equal(t, http.StatusOK, serve(h, http.MethodGet, "/v1/cities/"+testCityID+"/head", "Cookie", ended).Code)
	rec := send(h, http.MethodPost, "/v1/auth/logout", "", "Cookie", ended, "Origin", site)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Negative(t, cookieNamed(t, rec, "__Host-agentcity_session").MaxAge)
}

func TestNoWebsiteSignInWithoutAnAddress(t *testing.T) {
	deps, _ := webDeps(VisibilityPrivate)
	deps.PublicURL = ""
	h := NewHandler(deps)
	for _, target := range []string{"/v1/auth/github/login", "/v1/auth/github/callback?code=good&state=x"} {
		assert.Equal(t, http.StatusNotFound, serve(h, http.MethodGet, target).Code, target)
	}
	assert.Equal(t, http.StatusUnauthorized, serve(h, http.MethodGet, "/v1/cities/"+testCityID+"/head",
		"Cookie", "agentcity_session=owner-token").Code, "cookies are not read")
}
