package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// Signing in on the website, with GitHub's web flow. The session lives in a
// cookie that scripts cannot read and that only this site can put to use.
const (
	sessionCookie = "agentcity_session"
	stateCookie   = "agentcity_oauth"
	sessionLife   = 30 * 24 * time.Hour
	stateLife     = 10 * time.Minute
	callbackPath  = "/v1/auth/github/callback"
)

// returnPattern is where a sign-in may lead back to: never off this site.
var returnPattern = regexp.MustCompile(`^/c/cty_[0-9a-f]{24}$`)

// WebSignIn is the OAuth web flow of the app that the CLI signs in with.
type WebSignIn interface {
	AuthorizeURL(redirectURI, state string) string
	ExchangeCode(ctx context.Context, code, redirectURI string) (string, error)
}

// cookieName is name, tied to this host alone when the site has TLS.
func (d Deps) cookieName(name string) string {
	if d.secureCookies() {
		return "__Host-" + name
	}
	return name // a server on this machine, without TLS
}

func (d Deps) secureCookies() bool { return strings.HasPrefix(d.PublicURL, "https://") }

// setCookie sets a cookie for maxAge, or removes it when maxAge is negative.
func (d Deps) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure is off only for a server on this machine
		Name: d.cookieName(name), Value: value, Path: "/", MaxAge: int(maxAge / time.Second),
		HttpOnly: true, Secure: d.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

// cookieValue is the value of one of our cookies. Without a website there are none.
func (d Deps) cookieValue(r *http.Request, name string) string {
	if d.PublicURL == "" {
		return ""
	}
	c, err := r.Cookie(d.cookieName(name))
	if err != nil || len(c.Value) > maxTokenLen {
		return ""
	}
	return c.Value
}

// newSessionToken is 256 random bits.
func newSessionToken() string {
	random := make([]byte, sessionTokenSize)
	_, _ = rand.Read(random) // documented never to fail on supported systems
	return base64.RawURLEncoding.EncodeToString(random)
}

// webSignIn sends a browser to GitHub. The cookie keeps what the way back must
// match, and where to go then.
func webSignIn(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.PublicURL == "" {
			noSuchEndpoint(w, r)
			return
		}
		next := r.URL.Query().Get("next")
		if !returnPattern.MatchString(next) {
			next = "/"
		}
		state := newSessionToken()
		d.setCookie(w, stateCookie, state+"|"+next, stateLife)
		http.Redirect(w, r, d.Web.AuthorizeURL(d.PublicURL+callbackPath, state), http.StatusFound)
	}
}

// webCallback is where GitHub sends the browser back to.
func webCallback(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.PublicURL == "" {
			noSuchEndpoint(w, r)
			return
		}
		if d.SignIns != nil && throttled(w, r, d.SignIns, "sign_in", "signin:"+clientAddress(r, d.TrustedProxies)) {
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer") // this address carries the code
		state, next, _ := strings.Cut(d.cookieValue(r, stateCookie), "|")
		query := r.URL.Query()
		if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(query.Get("state"))) != 1 ||
			!(next == "/" || returnPattern.MatchString(next)) {
			writeError(w, http.StatusBadRequest, "bad_request", "that sign-in did not start here, try again")
			return
		}
		d.setCookie(w, stateCookie, "", -time.Second)
		if query.Get("error") != "" { // cancelled on GitHub
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		d.finishWebSignIn(w, r, query.Get("code"), next)
	}
}

func (d Deps) finishWebSignIn(w http.ResponseWriter, r *http.Request, code, next string) {
	start := time.Now()
	var profile GitHubProfile
	token, err := d.Web.ExchangeCode(r.Context(), code, d.PublicURL+callbackPath)
	if err == nil {
		profile, err = d.GitHub.CheckToken(r.Context(), token)
	}
	switch {
	case errors.Is(err, ErrNotOurToken):
		writeError(w, http.StatusUnauthorized, "unauthorized", "GitHub does not accept that sign-in")
		return
	case err != nil:
		githubUnavailable(w, r, err)
		return
	}
	user, err := d.Accounts.UpsertGitHubUser(r.Context(), profile)
	if err != nil {
		serverError(w, r, err)
		return
	}
	session := newSessionToken()
	err = d.Accounts.AddWebSession(r.Context(), user.ID, HashToken(d.SessionSecret, session), time.Now().Add(sessionLife))
	if err != nil {
		serverError(w, r, err)
		return
	}
	infoOf(r.Context()).userID = user.ID
	logging.FromContext(r.Context()).Info("auth.web_signed_in", zap.String("event", "auth.web_signed_in"),
		zap.String("user_id", user.ID), zap.Int64("duration_ms", time.Since(start).Milliseconds()))
	d.setCookie(w, sessionCookie, session, sessionLife)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// whoAmI tells the website who is looking at it.
func whoAmI(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := d.signedIn(r)
		switch {
		case err != nil:
			failSignIn(w, r, err)
		case user == nil:
			unauthorized(w)
		default:
			infoOf(r.Context()).userID = user.ID
			writeJSON(w, http.StatusOK, map[string]string{"username": user.Username, "avatarUrl": user.AvatarURL})
		}
	}
}
