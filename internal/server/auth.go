package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// maxTokenLen is far longer than any token the server issues.
const maxTokenLen = 256

var (
	cityIDPattern = regexp.MustCompile(`^cty_[0-9a-f]{24}$`)
	errBadToken   = errors.New("the session token is not valid")
	errCrossSite  = errors.New("the request came from another site")
)

// Users finds who a session token belongs to.
type Users interface {
	UserByTokenHash(ctx context.Context, hash string) (*User, error)
}

// Cities finds a city by its id.
type Cities interface {
	City(ctx context.Context, id string) (*City, error)
}

// HashToken is how a session token is stored and looked up. Without the
// server's secret, a copy of the database holds nothing that signs anyone in.
func HashToken(secret []byte, token string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(token)) // a hash never fails to write
	return hex.EncodeToString(mac.Sum(nil))
}

// signedIn returns who sent r, from its Authorization header or else its
// session cookie: nil without either, errBadToken when the header does not
// carry a token of a signed-in device, and errCrossSite when the cookie came
// with a change that another site asked for.
func (d Deps) signedIn(r *http.Request) (*User, error) {
	if r.Header.Get("Authorization") == "" {
		return d.visitor(r)
	}
	token, ok := bearerToken(r)
	if !ok {
		return nil, errBadToken
	}
	user, err := d.Users.UserByTokenHash(r.Context(), HashToken(d.SessionSecret, token))
	if errors.Is(err, ErrNotFound) && user == nil {
		return nil, errBadToken
	}
	return user, err
}

// visitor is whose session cookie r carries. A session that has ended leaves
// an anonymous visitor, who may still see public cities.
func (d Deps) visitor(r *http.Request) (*User, error) {
	token := d.cookieValue(r, sessionCookie)
	if token == "" {
		return nil, nil
	}
	// A browser adds cookies to requests that other sites make, and names the
	// site that makes a change.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != d.PublicURL {
		return nil, errCrossSite
	}
	user, err := d.Users.UserByTokenHash(r.Context(), HashToken(d.SessionSecret, token))
	if errors.Is(err, ErrNotFound) && user == nil {
		return nil, nil
	}
	return user, err
}

// failSignIn answers a request whose sender could not be told.
func failSignIn(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errBadToken):
		unauthorized(w)
	case errors.Is(err, errCrossSite):
		writeError(w, http.StatusForbidden, "cross_site", "that request did not come from this site")
	default:
		serverError(w, r, err)
	}
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	ok := found && strings.EqualFold(scheme, "Bearer") && token != "" && len(token) <= maxTokenLen
	return token, ok
}

// access is what a request wants to do with a city.
type access int

const (
	readAccess  access = iota // see it
	writeAccess               // change its content
	ownerAccess               // change who can see or change it
)

// refusal says why u may not have need of c, or "" when they may. u is nil for
// an anonymous request.
func refusal(c *City, u *User, need access) string {
	if need == readAccess && c.Visibility == VisibilityPublic {
		return ""
	}
	if u == nil || u.ID == "" {
		return "anonymous"
	}
	if u.ID == c.OwnerID {
		return ""
	}
	role := ""
	for _, m := range c.Members {
		if m.UserID == u.ID {
			role = m.Role
		}
	}
	switch {
	case role != RoleEditor && role != RoleViewer:
		return "not_member"
	case need == ownerAccess:
		return "owner_only"
	case need == writeAccess && role != RoleEditor:
		return "read_only"
	}
	return ""
}

// cityHandler serves a request that is allowed on c. u is nil for an anonymous
// reader of a public city.
type cityHandler func(w http.ResponseWriter, r *http.Request, c *City, u *User)

// forCity lets a request through to next only when its sender has need of the
// city named in the path. Every route that touches a city goes through it.
func forCity(d Deps, need access, next cityHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		info := infoOf(r.Context())
		user, err := d.signedIn(r)
		switch {
		case err != nil:
			failSignIn(w, r, err)
			return
		case user != nil:
			info.userID = user.ID
		}
		id := r.PathValue("id")
		if !cityIDPattern.MatchString(id) {
			writeError(w, http.StatusNotFound, "not_found", "no such city")
			return
		}
		info.cityID = id
		r = r.WithContext(logging.WithCityID(r.Context(), id))
		city, err := d.Cities.City(r.Context(), id)
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "not_found", "no such city")
			return
		case err != nil:
			serverError(w, r, err)
			return
		}
		if reason := refusal(city, user, need); reason != "" {
			deny(w, r, user, reason)
			return
		}
		next(w, r, city, user)
	}
}

// deny answers a request that its sender may not make, for the reason that
// refusal gave.
func deny(w http.ResponseWriter, r *http.Request, u *User, reason string) {
	fields := []zap.Field{zap.String("event", "authz.denied"), zap.String("reason", reason)}
	if u != nil {
		fields = append(fields, zap.String("user_id", u.ID))
	}
	logging.FromContext(r.Context()).Warn("authz.denied", fields...)
	if u == nil {
		unauthorized(w)
		return
	}
	writeError(w, http.StatusForbidden, "forbidden", "you may not do that with this city")
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "unauthorized", "sign in with agentcity login")
}

// serverError logs why a request failed and tells the client only that it did.
func serverError(w http.ResponseWriter, r *http.Request, err error) {
	fields := []zap.Field{zap.String("event", "server.request_failed"), zap.Error(err)}
	if userID := infoOf(r.Context()).userID; userID != "" {
		fields = append(fields, zap.String("user_id", userID))
	}
	logging.FromContext(r.Context()).Error("server.request_failed", fields...)
	writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
}
