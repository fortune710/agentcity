//go:build integration

package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/city"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

type openLimiter struct{}

func (openLimiter) Allow(context.Context, string) (time.Duration, error) { return 0, nil }

// syncAPI is the API on a real store, with a signed-in user for each token.
type syncAPI struct {
	store *Store
	url   string
	logs  *observer.ObservedLogs
	users map[string]*User
}

func newSyncAPI(t *testing.T, around ...func(*Store) SyncStore) *syncAPI {
	t.Helper()
	store := testStore(t)
	core, logs := observer.New(zap.DebugLevel)
	secret := []byte(strings.Repeat("s", 32))
	api := &syncAPI{store: store, logs: logs, users: map[string]*User{}}
	for i, token := range []string{"owner", "editor", "viewer", "stranger"} {
		u, err := store.UpsertGitHubUser(context.Background(), GitHubProfile{ID: int64(i + 1), Username: token})
		require.NoError(t, err)
		require.NoError(t, store.AddDeviceToken(context.Background(), u.ID, HashToken(secret, token)))
		api.users[token] = u
	}
	var sync SyncStore = store
	for _, wrap := range around {
		sync = wrap(store)
	}
	srv := httptest.NewServer(NewHandler(Deps{
		Log: zap.New(core), Users: store, Cities: store, Sync: sync, Sharing: store, Members: store,
		Limiter: openLimiter{}, SessionSecret: secret,
	}))
	t.Cleanup(srv.Close)
	api.url = srv.URL
	return api
}

// send makes a request with a gzipped JSON body and returns the answer.
func (a *syncAPI) send(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var payload bytes.Buffer
	if body != nil {
		zw := gzip.NewWriter(&payload)
		require.NoError(t, json.NewEncoder(zw).Encode(body))
		require.NoError(t, zw.Close())
	}
	req, err := http.NewRequest(method, a.url+path, &payload)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req) // asks for gzip and undoes it itself
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	var out map[string]any
	if res.StatusCode != http.StatusNoContent {
		require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	}
	return res.StatusCode, out
}

func aDocument(files ...string) citysync.Document {
	c := &city.City{
		Version: 1, Name: "shop", Grid: city.Grid{Unit: 1, RoadWidth: 2},
		Districts: []city.District{{ID: "dst_core", Path: "core"}},
	}
	metrics := map[string]citysync.Metrics{}
	for i, f := range files {
		c.Buildings = append(c.Buildings, city.Building{
			ID: "b_" + strings.TrimSuffix(strings.TrimPrefix(f, "core/"), ".go"), Path: &f, DistrictID: "dst_core",
			Pos: city.Pos{X: float64(i * 3)}, Footprint: city.Footprint{W: 1, D: 1}, LotStatus: "occupied",
		})
		metrics[f] = citysync.Metrics{LOC: 10, Bytes: 300, Language: "go", Tier: "house"}
	}
	return citysync.NewDocument(c, metrics)
}

func patch(t *testing.T, base int, from, to citysync.Document) map[string]any {
	t.Helper()
	ops, err := citysync.Diff(from, to)
	require.NoError(t, err)
	return map[string]any{"baseVersion": base, "ops": ops}
}

func (a *syncAPI) create(t *testing.T, doc citysync.Document) string {
	t.Helper()
	status, body := a.send(t, http.MethodPost, "/v1/cities", "owner", doc)
	require.Equal(t, http.StatusCreated, status, body)
	return body["cityId"].(string)
}

func (a *syncAPI) document(t *testing.T, id string) (int64, citysync.Document) {
	t.Helper()
	status, body := a.send(t, http.MethodGet, "/v1/cities/"+id, "owner", nil)
	require.Equal(t, http.StatusOK, status, body)
	raw, err := json.Marshal(body["document"])
	require.NoError(t, err)
	var doc citysync.Document
	require.NoError(t, json.Unmarshal(raw, &doc))
	return int64(body["version"].(float64)), doc
}

// expireLock makes the lock look as old as one left by a server that died.
func (s *Store) expireLock(ctx context.Context, id string) error {
	_, err := s.db.Collection(citiesCollection).UpdateByID(ctx, id,
		bson.M{"$set": bson.M{"lockedUntil": time.Now().Add(-time.Second)}})
	return err
}

func TestSyncingANewCity(t *testing.T) {
	api := newSyncAPI(t)
	doc := aDocument("core/a.go", "core/b.go")

	status, _ := api.send(t, http.MethodPost, "/v1/cities", "", doc)
	assert.Equal(t, http.StatusUnauthorized, status)
	status, created := api.send(t, http.MethodPost, "/v1/cities", "owner", doc)
	require.Equal(t, http.StatusCreated, status, created)
	id := created["cityId"].(string)
	assert.EqualValues(t, 1, created["version"])
	assert.Equal(t, doc.LayoutHash(), created["layoutHash"])
	assert.Equal(t, doc.MetricsHash(), created["metricsHash"])

	stored, err := api.store.City(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, api.users["owner"].ID, stored.OwnerID)
	assert.Equal(t, VisibilityPrivate, stored.Visibility)
	assert.Equal(t, VerificationSelfReported, stored.Verification)
	assert.Nil(t, stored.Repo, "a folder without git")
	assert.Nil(t, stored.CommitSHA)
	assert.Equal(t, 2, stored.BuildingCount)

	status, head := api.send(t, http.MethodGet, "/v1/cities/"+id+"/head", "owner", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, doc.LayoutHash(), head["layoutHash"])
	assert.Equal(t, doc.MetricsHash(), head["metricsHash"])
	version, got := api.document(t, id)
	assert.EqualValues(t, 1, version)
	assert.Equal(t, doc, got)
	status, _ = api.send(t, http.MethodGet, "/v1/cities/"+id, "stranger", nil)
	assert.Equal(t, http.StatusForbidden, status)

	done := api.logs.FilterMessage("sync.initial_completed").All()
	require.Len(t, done, 1)
	fields := done[0].ContextMap()
	assert.Equal(t, id, fields["city_id"])
	assert.EqualValues(t, 2, fields["building_count"])
	assert.Equal(t, api.users["owner"].ID, fields["user_id"])
	assert.Contains(t, fields, "duration_ms")

	status, bad := api.send(t, http.MethodPost, "/v1/cities", "owner", aDocument("../etc/passwd"))
	assert.Equal(t, http.StatusUnprocessableEntity, status, bad)
	status, _ = api.send(t, http.MethodPost, "/v1/cities", "owner", map[string]any{"name": "x", "state": 1})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

func TestPatchingACity(t *testing.T) {
	api := newSyncAPI(t)
	ctx := context.Background()
	first := aDocument("core/a.go", "core/b.go")
	id := api.create(t, first)
	path := "/v1/cities/" + id

	second := aDocument("core/a.go", "core/c.go")
	second.CommitSHA = new(string)
	*second.CommitSHA = strings.Repeat("ab", 20)
	status, done := api.send(t, http.MethodPatch, path, "owner", patch(t, 1, first, second))
	require.Equal(t, http.StatusOK, status, done)
	assert.EqualValues(t, 2, done["version"])
	assert.Equal(t, second.LayoutHash(), done["layoutHash"])
	version, got := api.document(t, id)
	assert.EqualValues(t, 2, version)
	assert.Equal(t, second, got)

	latest, err := api.store.LatestVersion(ctx, id)
	require.NoError(t, err)
	assert.EqualValues(t, 2, latest.Version)
	assert.Equal(t, api.users["owner"].ID, latest.AuthorID)
	history, err := api.store.MetricHistory(ctx, id, "b_c")
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, second.CommitSHA, history[0].CommitSHA)

	// A change made from version 1 is too late now.
	status, refused := api.send(t, http.MethodPatch, path, "owner", patch(t, 1, first, aDocument("core/a.go")))
	require.Equal(t, http.StatusConflict, status, refused)
	assert.EqualValues(t, 2, refused["version"])
	conflict := api.logs.FilterMessage("sync.conflict_409").All()
	require.Len(t, conflict, 1)
	assert.EqualValues(t, 1, conflict[0].ContextMap()["base_version"])
	assert.Len(t, api.logs.FilterMessage("sync.patch_applied").All(), 1)

	// So is one that names something the server does not have.
	status, _ = api.send(t, http.MethodPatch, path, "owner", patch(t, 2, first, aDocument("core/a.go")))
	assert.Equal(t, http.StatusConflict, status)
	// One that could never apply, or leaves something that is not a city, is refused.
	for name, body := range map[string]any{
		"unsupported":   map[string]any{"baseVersion": 2, "ops": []citysync.Op{{Op: "move", Path: "/name"}}},
		"unknown field": map[string]any{"baseVersion": 2, "ops": []citysync.Op{{Op: "add", Path: "/src", Value: []byte(`1`)}}},
		"bad path":      patch(t, 2, second, aDocument("../x.go")),
		"no operations": map[string]any{"baseVersion": 2, "ops": []citysync.Op{}},
	} {
		status, answer := api.send(t, http.MethodPatch, path, "owner", body)
		assert.Equal(t, http.StatusUnprocessableEntity, status, "%s: %v", name, answer)
	}
	version, got = api.document(t, id)
	assert.EqualValues(t, 2, version, "nothing refused was applied")
	assert.Equal(t, second, got)

	_, err = api.store.db.Collection(citiesCollection).UpdateByID(ctx, id, bson.M{"$set": bson.M{"members": []Member{
		{UserID: api.users["editor"].ID, Role: RoleEditor}, {UserID: api.users["viewer"].ID, Role: RoleViewer},
	}}})
	require.NoError(t, err)
	third := aDocument("core/a.go")
	status, _ = api.send(t, http.MethodPatch, path, "viewer", patch(t, 2, second, third))
	assert.Equal(t, http.StatusForbidden, status)
	status, answer := api.send(t, http.MethodPatch, path, "editor", patch(t, 2, second, third))
	require.Equal(t, http.StatusOK, status, answer)
}

func TestOnlyOneOfTwoWritersWins(t *testing.T) {
	api := newSyncAPI(t)
	first := aDocument("core/a.go")
	path := "/v1/cities/" + api.create(t, first)
	bodies := []map[string]any{
		patch(t, 1, first, aDocument("core/a.go", "core/b.go")),
		patch(t, 1, first, aDocument("core/a.go", "core/c.go")),
	}
	statuses := make([]int, len(bodies))
	var wg sync.WaitGroup
	for i, body := range bodies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i], _ = api.send(t, http.MethodPatch, path, "owner", body)
		}()
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, statuses)
}

func TestALockLeftBehindExpires(t *testing.T) {
	api := newSyncAPI(t)
	ctx := context.Background()
	id := api.create(t, aDocument("core/a.go"))
	token, err := api.store.LockCity(ctx, id, 1)
	require.NoError(t, err)
	_, err = api.store.LockCity(ctx, id, 1)
	require.ErrorIs(t, err, ErrConflict, "one writer at a time")
	api.store.UnlockCity(ctx, id, "someone else's")
	_, err = api.store.LockCity(ctx, id, 1)
	require.ErrorIs(t, err, ErrConflict)
	api.store.UnlockCity(ctx, id, token)
	_, err = api.store.LockCity(ctx, id, 1)
	require.NoError(t, err)

	require.NoError(t, api.store.expireLock(ctx, id))
	stale, err := api.store.LockCity(ctx, id, 1)
	require.NoError(t, err, "a server that died does not block the city for good")
	_ = stale
	city, err := api.store.City(ctx, id)
	require.NoError(t, err)
	require.ErrorIs(t, api.store.CommitCity(ctx, city, token), ErrConflict, "the first writer lost its turn")
}

func TestACityLargerThanASmallRequestSyncs(t *testing.T) {
	api := newSyncAPI(t)
	files := make([]string, 600)
	for i := range files {
		files[i] = fmt.Sprintf("core/file%03d.go", i)
	}
	first := aDocument(files...)
	raw, err := json.Marshal(first)
	require.NoError(t, err)
	require.Greater(t, len(raw), smallBody.decoded)
	id := api.create(t, first)
	status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, first, aDocument("core/a.go")))
	require.Equal(t, http.StatusOK, status, answer)
}

// removedAfterFirstRead takes someone off a city once a request has been let
// in on the strength of being on it.
type removedAfterFirstRead struct {
	Cities
	once   sync.Once
	remove func()
}

func (r *removedAfterFirstRead) City(ctx context.Context, id string) (*City, error) {
	c, err := r.Cities.City(ctx, id)
	r.once.Do(r.remove)
	return c, err
}

func TestAnEditorRemovedWhileUploadingCannotCommit(t *testing.T) {
	api := newSyncAPI(t)
	ctx := context.Background()
	doc := aDocument("core/a.go")
	id := api.create(t, doc)
	members := func(list ...Member) {
		_, err := api.store.db.Collection(citiesCollection).UpdateByID(ctx, id,
			bson.M{"$set": bson.M{"members": append([]Member{}, list...)}})
		assert.NoError(t, err)
	}
	members(Member{UserID: api.users["editor"].ID, Role: RoleEditor})
	srv := httptest.NewServer(NewHandler(Deps{
		Log: zap.NewNop(), Users: api.store, Sync: api.store, Limiter: openLimiter{},
		SessionSecret: []byte(strings.Repeat("s", 32)),
		Cities:        &removedAfterFirstRead{Cities: api.store, remove: func() { members() }},
	}))
	t.Cleanup(srv.Close)
	api.url = srv.URL

	status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "editor",
		patch(t, 1, doc, aDocument("core/a.go", "core/b.go")))
	assert.Equal(t, http.StatusForbidden, status, answer)
	version, _ := api.document(t, id)
	assert.EqualValues(t, 1, version, "nothing was committed")
}

func TestALateWriterIsToldTheVersionTheCityIsAtNow(t *testing.T) {
	api := newSyncAPI(t)
	ctx := context.Background()
	doc := aDocument("core/a.go")
	id := api.create(t, doc)
	srv := httptest.NewServer(NewHandler(Deps{
		Log: zap.NewNop(), Users: api.store, Sync: api.store, Limiter: openLimiter{},
		SessionSecret: []byte(strings.Repeat("s", 32)),
		// Another writer finishes while this one's change is still arriving.
		Cities: &removedAfterFirstRead{Cities: api.store, remove: func() {
			_, err := api.store.db.Collection(citiesCollection).UpdateByID(ctx, id,
				bson.M{"$inc": bson.M{"version": 1}})
			assert.NoError(t, err)
		}},
	}))
	t.Cleanup(srv.Close)
	api.url = srv.URL

	status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner",
		patch(t, 1, doc, aDocument("core/a.go", "core/b.go")))
	require.Equal(t, http.StatusConflict, status, answer)
	assert.EqualValues(t, 2, answer["version"])
}

func TestNullDistrictsHashAsTheCityReadsBack(t *testing.T) {
	api := newSyncAPI(t)
	doc := aDocument("core/a.go")
	doc.Districts = nil
	status, answer := api.send(t, http.MethodPost, "/v1/cities", "owner", doc)
	require.Equal(t, http.StatusCreated, status, answer)
	_, stored := api.document(t, answer["cityId"].(string))
	assert.Equal(t, stored.LayoutHash(), answer["layoutHash"])
}
