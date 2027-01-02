package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

const sessionTokenSize = 32

// Accounts keeps users and the devices they are signed in on.
type Accounts interface {
	UpsertGitHubUser(ctx context.Context, p GitHubProfile) (*User, error)
	AddDeviceToken(ctx context.Context, userID, hash string) error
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
			logging.FromContext(r.Context()).Error("server.request_failed",
				zap.String("event", "server.request_failed"), zap.Error(err))
			writeError(w, http.StatusBadGateway, "github_unavailable", "GitHub could not be reached")
			return
		}
		user, err := d.Accounts.UpsertGitHubUser(r.Context(), profile)
		if err != nil {
			serverError(w, r, err)
			return
		}
		random := make([]byte, sessionTokenSize)
		_, _ = rand.Read(random) // documented never to fail on supported systems
		token := base64.RawURLEncoding.EncodeToString(random)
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

// signOut revokes the token it was called with, and no other.
func signOut(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := d.signedIn(r)
		switch {
		case errors.Is(err, errBadToken) || (err == nil && user == nil):
			unauthorized(w)
			return
		case err != nil:
			serverError(w, r, err)
			return
		}
		infoOf(r.Context()).userID = user.ID
		token, _ := bearerToken(r) // signedIn has accepted it
		if err := d.Accounts.RevokeDeviceToken(r.Context(), user.ID, HashToken(d.SessionSecret, token)); err != nil {
			serverError(w, r, err)
			return
		}
		logging.FromContext(r.Context()).Info("auth.token_revoked",
			zap.String("event", "auth.token_revoked"), zap.String("user_id", user.ID))
		w.WriteHeader(http.StatusNoContent)
	}
}
