package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// healthTimeout bounds the dependency checks of one health request.
const healthTimeout = 3 * time.Second

// Pinger is a dependency that can say whether it answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps is what the HTTP API is built from.
type Deps struct {
	Log   *zap.Logger
	Mongo Pinger
	Redis Pinger

	Users         Users
	Cities        Cities
	Sync          SyncStore
	Sharing       Sharing
	Members       Members
	Presence      *PresenceHub // without it there is no live presence
	Limiter       Limiter
	SessionSecret []byte
	// TrustedProxies are believed about who they forward for.
	TrustedProxies []netip.Prefix

	Accounts       Accounts
	GitHub         TokenChecker
	GitHubClientID string
	// PublicURL is the website's address, without which nobody can sign in on
	// it. Web signs them in.
	PublicURL string
	Web       WebSignIn
	// SignIns bounds exchanges more tightly than other requests, if set.
	SignIns Limiter
	// Limits bound what is synced; Writes and CityWrites, if set, how often by
	// one user and to one city.
	Limits     Limits
	Writes     Limiter
	CityWrites Limiter
	writes     *slots // whole-city writes in progress
	uploads    *slots // bodies of such writes still arriving
	reads      *slots // whole cities being read
}

// NewHandler returns the server's HTTP API.
func NewHandler(d Deps) http.Handler {
	d.Limits = d.Limits.withDefaults()
	if d.writes == nil {
		d.writes, d.uploads = newSlots(), newSlots()
	}
	if d.reads == nil {
		d.reads = newSlots()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(d))
	mux.HandleFunc("GET /v1/auth/github/config", signInConfig(d))
	mux.HandleFunc("POST /v1/auth/github/exchange", exchange(d))
	mux.HandleFunc("GET /v1/auth/github/login", webSignIn(d))
	mux.HandleFunc("GET "+callbackPath, webCallback(d))
	mux.HandleFunc("GET /v1/auth/me", whoAmI(d))
	mux.HandleFunc("POST /v1/auth/logout", signOut(d))
	mux.HandleFunc("POST /v1/cities", createCity(d))
	mux.HandleFunc("GET /v1/cities/{id}/head", forCity(d, readAccess, cityHead))
	mux.HandleFunc("GET /v1/cities/{id}", forCity(d, readAccess, getCity(d)))
	mux.HandleFunc("PATCH /v1/cities/{id}", forCity(d, writeAccess, patchCity(d)))
	mux.HandleFunc("GET /v1/cities/{id}/buildings", forCity(d, readAccess, buildingPage(d)))
	mux.HandleFunc("PATCH /v1/cities/{id}/visibility", forCity(d, ownerAccess, setVisibility(d)))
	mux.HandleFunc("GET /v1/cities/{id}/members", forCity(d, ownerAccess, listMembers(d)))
	mux.HandleFunc("POST /v1/cities/{id}/members", forCity(d, ownerAccess, inviteMember(d)))
	mux.HandleFunc("DELETE /v1/cities/{id}/members/{userId}", forCity(d, ownerAccess, removeMember(d)))
	if d.Presence != nil {
		mux.HandleFunc("GET /v1/cities/{id}/ws", forCity(d, memberAccess, presence(d)))
	}
	mux.HandleFunc("/v1/", noSuchEndpoint)
	mux.HandleFunc("/", noSuchEndpoint)
	return instrument(d.Log, limited{ServeMux: mux, limiter: d.Limiter, proxies: d.TrustedProxies, warn: new(sync.Once)})
}

func noSuchEndpoint(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
}

// cityHead lets a client see whether it has the latest version of a city.
func cityHead(w http.ResponseWriter, _ *http.Request, c *City, _ *User) {
	writeJSON(w, http.StatusOK, map[string]any{
		"cityId": c.ID, "version": c.Version, "layoutHash": c.LayoutHash, "metricsHash": c.MetricsHash,
		"commitSha": c.CommitSHA,
	})
}

func healthz(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		deps := []struct {
			name string
			Pinger
		}{{"mongodb", d.Mongo}, {"redis", d.Redis}}
		// Together, so that a hung one does not use up the other's time.
		errs := make([]error, len(deps))
		var wg sync.WaitGroup
		for i, dep := range deps {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = dep.Ping(ctx)
			}()
		}
		wg.Wait()
		var failed []string
		for i, dep := range deps {
			if err := errs[i]; err != nil {
				failed = append(failed, dep.name)
				logging.FromContext(r.Context()).Error("server.dependency_down",
					zap.String("event", "server.dependency_down"), zap.String("dependency", dep.name), zap.Error(err))
			}
		}
		if failed != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "failed": failed})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	}
}

// writeJSON sends v as the response. A client that has gone away is not an error.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError sends a failure in the API's one shape. message is shown to users,
// so it must not carry internal details.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
