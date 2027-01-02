package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

const sessionTokenSize = 32

// Accounts keeps users and the devices and browsers they are signed in on.
type Accounts interface {
	UpsertGitHubUser(ctx context.Context, p GitHubProfile) (*User, error)
	AddDeviceToken(ctx context.Context, userID, hash string) error
	AddWebSession(ctx context.Context, userID, hash string, expires time.Time) error
	RevokeDeviceToken(ctx context.Context, userID, hash string) error
}

// signInConfig tells the CLI which OAuth app to sign in with. A client id is
// public.
func signInConfig(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"clientId": d.GitHubClientID})
	}
}

// exchange gives a session token for a GitHub access token that our OAuth app
// issued. The GitHub token is checked and then forgotten.
func exchange(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.SignIns != nil && throttled(w, r, d.SignIns, "sign_in", "signin:"+clientAddress(r, d.TrustedProxies)) {
			return
		}
		var body struct {
			AccessToken string `json:"accessToken"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.AccessToken == "" || len(body.AccessToken) > maxTokenLen {
			writeError(w, http.StatusBadRequest, "bad_request", "accessToken is required")
			return
		}
		profile, err := d.GitHub.CheckToken(r.Context(), body.AccessToken)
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
		token := newSessionToken()
		if err := d.Accounts.AddDeviceToken(r.Context(), user.ID, HashToken(d.SessionSecret, token)); err != nil {
			serverError(w, r, err)
			return
		}
		infoOf(r.Context()).userID = user.ID
		logging.FromContext(r.Context()).Info("auth.device_exchanged",
			zap.String("event", "auth.device_exchanged"), zap.String("user_id", user.ID))
		writeJSON(w, http.StatusOK, map[string]any{
			"token": token,
			"user":  map[string]string{"id": user.ID, "username": user.Username, "avatarUrl": user.AvatarURL},
		})
	}
}

// signOut revokes the token or cookie it was called with, and no other.
func signOut(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := d.signedIn(r)
		if err != nil {
			failSignIn(w, r, err)
			return
		}
		token, inHeader := bearerToken(r) // signedIn has accepted it
		if !inHeader {
			token = d.cookieValue(r, sessionCookie)
		}
		forget := func() {
			if !inHeader {
				d.setCookie(w, sessionCookie, "", -time.Second)
			}
		}
		if user == nil {
			if inHeader || token == "" {
				unauthorized(w)
				return
			}
			forget() // the session had already ended
			w.WriteHeader(http.StatusNoContent)
			return
		}
		infoOf(r.Context()).userID = user.ID
		if err := d.Accounts.RevokeDeviceToken(r.Context(), user.ID, HashToken(d.SessionSecret, token)); err != nil {
			serverError(w, r, err)
			return
		}
		forget() // only now: a browser that lost it could not try again
		logging.FromContext(r.Context()).Info("auth.token_revoked",
			zap.String("event", "auth.token_revoked"), zap.String("user_id", user.ID))
		w.WriteHeader(http.StatusNoContent)
	}
}

// githubUnavailable logs why GitHub could not be asked.
func githubUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	logging.FromContext(r.Context()).Error("server.request_failed",
		zap.String("event", "server.request_failed"), zap.Error(err))
	writeError(w, http.StatusBadGateway, "github_unavailable", "GitHub could not be reached")
}
