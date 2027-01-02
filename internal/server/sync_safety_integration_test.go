//go:build integration

package server

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"

	citysync "github.com/fortune710/agentcity/internal/sync"
)

// meddler is the real store with things going wrong at chosen moments. Each
// hook runs once.
type meddler struct {
	*Store
	beforePut, afterPut, beforeRead, createCity func() error
	commit, afterCommit                         func() error
}

func once(hook *func() error) error {
	run := *hook
	if run == nil {
		return nil
	}
	*hook = nil
	return run()
}

func (m *meddler) PutBuildings(ctx context.Context, docs []BuildingDoc) error {
	if err := once(&m.beforePut); err != nil {
		return err
	}
	if err := m.Store.PutBuildings(ctx, docs); err != nil {
		return err
	}
	return once(&m.afterPut)
}

func (m *meddler) Buildings(ctx context.Context, cityID, rev, after string, limit int) ([]BuildingDoc, error) {
	if err := once(&m.beforeRead); err != nil {
		return nil, err
	}
	return m.Store.Buildings(ctx, cityID, rev, after, limit)
}

func (m *meddler) CreateCity(ctx context.Context, c *City) error {
	if err := once(&m.createCity); err != nil {
		return err
	}
	return m.Store.CreateCity(ctx, c)
}

func (m *meddler) CommitCity(ctx context.Context, c *City, token string) error {
	if err := once(&m.commit); err != nil {
		return err
	}
	if err := m.Store.CommitCity(ctx, c, token); err != nil {
		return err
	}
	return once(&m.afterCommit)
}

// buildingsOf counts the stored buildings of a city, in every set.
func buildingsOf(t *testing.T, api *syncAPI, id string) int64 {
	t.Helper()
	n, err := api.store.db.Collection(buildingsCollection).CountDocuments(context.Background(), bson.M{"cityId": id})
	require.NoError(t, err)
	return n
}

func meddled(t *testing.T) (*syncAPI, *meddler) {
	t.Helper()
	m := &meddler{}
	api := newSyncAPI(t, func(s *Store) SyncStore {
		m.Store = s
		return m
	})
	return api, m
}

var errLost = errors.New("connection lost")

func TestAChangeCutShortLeavesTheCityAsItWas(t *testing.T) {
	api, m := meddled(t)
	first, second := aDocument("core/a.go", "core/b.go"), aDocument("core/a.go", "core/c.go")
	id := api.create(t, first)
	m.afterPut = func() error { return errLost }

	status, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, first, second))
	require.Equal(t, http.StatusInternalServerError, status)
	version, got := api.document(t, id)
	assert.EqualValues(t, 1, version)
	assert.Equal(t, first, got, "nothing of the failed change shows")

	status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, first, second))
	require.Equal(t, http.StatusOK, status, answer)
	_, got = api.document(t, id)
	assert.Equal(t, second, got, "nor afterwards")
}

func TestAWriterThatLostItsTurnChangesNothing(t *testing.T) {
	api, m := meddled(t)
	first := aDocument("core/a.go")
	slow, fast := aDocument("core/a.go", "core/slow.go"), aDocument("core/a.go", "core/fast.go")
	id := api.create(t, first)
	// The first writer stalls past its lock, and another gets in.
	m.beforePut = func() error {
		require.NoError(t, api.store.expireLock(context.Background(), id))
		status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, first, fast))
		require.Equal(t, http.StatusOK, status, answer)
		return nil
	}

	status, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, first, slow))
	require.Equal(t, http.StatusConflict, status)
	version, got := api.document(t, id)
	assert.EqualValues(t, 2, version)
	assert.Equal(t, fast, got)
	assert.EqualValues(t, 3, buildingsOf(t, api, id), "the first set and the one that won")
	history, err := api.store.MetricHistory(context.Background(), id, "b_slow")
	require.NoError(t, err)
	assert.Empty(t, history, "a refused change records no counts")
}

func TestAReadIsOfOneVersion(t *testing.T) {
	// After three, the set this read began on is gone and it has to start again.
	for name, writes := range map[string]int{"one change meanwhile": 1, "three": 3} {
		t.Run(name, func(t *testing.T) {
			api, m := meddled(t)
			versions := []citysync.Document{
				aDocument("core/a.go", "core/b.go"), aDocument("core/a.go", "core/c.go"),
				aDocument("core/d.go"), aDocument("core/e.go", "core/f.go", "core/g.go"),
			}
			id := api.create(t, versions[0])
			m.beforeRead = func() error {
				// This read of the buildings comes after the city was read.
				for n := range writes {
					status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner",
						patch(t, n+1, versions[n], versions[n+1]))
					require.Equal(t, http.StatusOK, status, answer)
				}
				return nil
			}
			version, got := api.document(t, id)
			assert.Equal(t, versions[version-1], got)
		})
	}
}

func TestAFailedFirstSyncLeavesNothing(t *testing.T) {
	api, m := meddled(t)
	m.createCity = func() error { return errLost }
	status, _ := api.send(t, http.MethodPost, "/v1/cities", "owner", aDocument("core/a.go"))
	require.Equal(t, http.StatusInternalServerError, status)
	left, err := api.store.db.Collection(buildingsCollection).CountDocuments(context.Background(), bson.M{})
	require.NoError(t, err)
	assert.Zero(t, left)
}

func TestOldSetsOfBuildingsAreCleared(t *testing.T) {
	api := newSyncAPI(t)
	docs := []citysync.Document{aDocument("core/a.go"), aDocument("core/b.go")}
	id := api.create(t, docs[0])
	for n := range 6 {
		status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner",
			patch(t, n+1, docs[n%2], docs[(n+1)%2]))
		require.Equal(t, http.StatusOK, status, answer)
	}
	kept, err := api.store.db.Collection(buildingsCollection).CountDocuments(context.Background(), bson.M{"cityId": id})
	require.NoError(t, err)
	assert.LessOrEqual(t, kept, int64(3), "the current set, and those a read may still be on")
}

func TestAChangeOfTooManyOperationsIsRefused(t *testing.T) {
	api := newSyncAPI(t)
	id := api.create(t, aDocument("core/a.go"))
	ops := make([]citysync.Op, maxOps+1)
	status, answer := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner",
		map[string]any{"baseVersion": 1, "ops": ops})
	assert.Equal(t, http.StatusRequestEntityTooLarge, status, answer)
}

func TestAFailedChangeLeavesNoSetBehind(t *testing.T) {
	for name, fail := range map[string]func(*meddler){
		"writing the buildings": func(m *meddler) { m.afterPut = func() error { return errLost } },
		"committing":            func(m *meddler) { m.commit = func() error { return errLost } },
	} {
		t.Run(name, func(t *testing.T) {
			api, m := meddled(t)
			first := aDocument("core/a.go")
			id := api.create(t, first)
			fail(m)
			status, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner",
				patch(t, 1, first, aDocument("core/a.go", "core/b.go")))
			require.Equal(t, http.StatusInternalServerError, status)
			assert.EqualValues(t, 1, buildingsOf(t, api, id), "only the current set is left")
		})
	}
}

func TestACommitWhoseAnswerIsLostKeepsItsSet(t *testing.T) {
	api, m := meddled(t)
	first, second := aDocument("core/a.go"), aDocument("core/a.go", "core/b.go")
	id := api.create(t, first)
	m.afterCommit = func() error { return errLost }

	status, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, first, second))
	require.Equal(t, http.StatusInternalServerError, status)
	version, got := api.document(t, id)
	assert.EqualValues(t, 2, version)
	assert.Equal(t, second, got, "the city points at the set, so it stays")
}
