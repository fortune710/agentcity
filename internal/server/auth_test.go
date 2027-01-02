package server

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest/observer"
)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

const testCityID = "cty_0123456789abcdef01234567"

// directory is the users and cities that a handler test knows.
type directory struct {
	users  map[string]*User // by token
	cities map[string]*City
	err    error
}

func (d directory) UserByTokenHash(_ context.Context, hash string) (*User, error) {
	for token, u := range d.users {
		if HashToken(testSecret, token) == hash {
			return u, d.err
		}
	}
	return nil, errors.Join(ErrNotFound, d.err)
}

func (d directory) City(_ context.Context, id string) (*City, error) {
	if c, ok := d.cities[id]; ok {
		return c, nil
	}
	return nil, ErrNotFound
}

func cityOf(visibility string) (Deps, *observer.ObservedLogs, directory) {
	dir := directory{
		users: map[string]*User{
			"owner-token":    {ID: "usr_owner"},
			"editor-token":   {ID: "usr_editor"},
			"viewer-token":   {ID: "usr_viewer"},
			"stranger-token": {ID: "usr_stranger"},
		},
		cities: map[string]*City{testCityID: {
			ID: testCityID, OwnerID: "usr_owner", Name: "secret-project", Visibility: visibility,
			Version: 3, LayoutHash: "abc",
			Members: []Member{{UserID: "usr_editor", Role: RoleEditor}, {UserID: "usr_viewer", Role: RoleViewer}},
		}},
	}
	deps, logs := testDeps()
	deps.Users, deps.Cities, deps.SessionSecret = dir, dir, testSecret
	return deps, logs, dir
}

func as(token string) []string {
	if token == "" {
		return nil
	}
	return []string{"Authorization", "Bearer " + token}
}

func TestWhoMayDoWhatWithACity(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPrivate)
	served := func(need access) http.Handler {
		mux := http.NewServeMux()
		mux.Handle("/v1/cities/{id}", forCity(deps, need, func(w http.ResponseWriter, _ *http.Request, _ *City, _ *User) {
			w.WriteHeader(http.StatusNoContent)
		}))
		return mux
	}
	for token, want := range map[string][3]int{ // read, write, own
		"owner-token":    {204, 204, 204},
		"editor-token":   {204, 204, 403},
		"viewer-token":   {204, 403, 403},
		"stranger-token": {403, 403, 403},
		"":               {401, 401, 401},
		"made-up":        {401, 401, 401},
	} {
		for i, need := range []access{readAccess, writeAccess, ownerAccess} {
			rec := serve(served(need), http.MethodGet, "/v1/cities/"+testCityID, as(token)...)
			assert.Equal(t, want[i], rec.Code, "%q asking for %d", token, need)
			assert.NotContains(t, rec.Body.String(), "secret-project")
		}
	}
}

func TestAPublicCityCanBeReadByAnyoneAndChangedByNoMore(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPublic)
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/cities/"+testCityID+"/head")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"cityId":"`+testCityID+`","version":3,"layoutHash":"abc","metricsHash":"","commitSha":null}`, rec.Body.String())

	city := &City{Visibility: VisibilityPublic, OwnerID: "usr_owner"}
	assert.NotEmpty(t, refusal(city, nil, writeAccess))
	assert.NotEmpty(t, refusal(city, &User{ID: "usr_stranger"}, writeAccess))
	// A visibility that is not exactly "public" is private.
	assert.NotEmpty(t, refusal(&City{Visibility: "Public"}, nil, readAccess))
}

func TestRefusalsAreLoggedWithWhoAndWhatButNoToken(t *testing.T) {
	deps, logs, _ := cityOf(VisibilityPrivate)
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/cities/"+testCityID+"/head", as("stranger-token")...)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	denied := logs.FilterMessage("authz.denied").All()
	if assert.Len(t, denied, 1) {
		fields := denied[0].ContextMap()
		assert.Equal(t, "usr_stranger", fields["user_id"])
		assert.Equal(t, testCityID, fields["city_id"])
		assert.Equal(t, "not_member", fields["reason"])
	}
	done := logs.FilterMessage("server.request_completed").All()
	if assert.Len(t, done, 1) {
		assert.Equal(t, "usr_stranger", done[0].ContextMap()["user_id"])
		assert.Equal(t, testCityID, done[0].ContextMap()["city_id"])
		assert.Equal(t, "/v1/cities/{id}/head", done[0].ContextMap()["route"])
	}
	for _, entry := range logs.All() {
		assert.NotContains(t, entry.ContextMap(), "authorization")
		for _, value := range entry.ContextMap() {
			assert.NotEqual(t, "stranger-token", value)
		}
	}
}

func TestCitiesThatAreNotThere(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPrivate)
	h := NewHandler(deps)
	for _, id := range []string{"cty_ffffffffffffffffffffffff", "not-an-id"} {
		rec := serve(h, http.MethodGet, "/v1/cities/"+id+"/head", as("owner-token")...)
		assert.Equal(t, http.StatusNotFound, rec.Code, id)
	}
	for _, header := range []string{"owner-token", "Basic owner-token", "Bearer ", "Bearer " + string(make([]byte, 300))} {
		rec := serve(h, http.MethodGet, "/v1/cities/"+testCityID+"/head", "Authorization", header)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
	}
}

func TestAStoreFailureIsA500WithoutDetails(t *testing.T) {
	deps, logs, dir := cityOf(VisibilityPrivate)
	dir.err = errors.New("connection to db-host lost")
	deps.Users = dir
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/cities/"+testCityID+"/head", as("owner-token")...)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "db-host")
	assert.Equal(t, 1, logs.FilterMessage("server.request_failed").Len())
}

func TestTokensAreHashedWithTheServersSecret(t *testing.T) {
	assert.Len(t, HashToken(testSecret, "t"), 64)
	assert.NotEqual(t, HashToken(testSecret, "t"), HashToken([]byte("another secret"), "t"))
}

type brokenCities struct{ err error }

func (b brokenCities) City(context.Context, string) (*City, error) { return nil, b.err }

func TestAFailureAfterSignInSaysWhoItHappenedTo(t *testing.T) {
	deps, logs, _ := cityOf(VisibilityPrivate)
	deps.Cities = brokenCities{errors.New("connection lost")}
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/cities/"+testCityID+"/head", as("owner-token")...)
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	failed := logs.FilterMessage("server.request_failed").All()
	require.Len(t, failed, 1)
	assert.Equal(t, "usr_owner", failed[0].ContextMap()["user_id"])
}
