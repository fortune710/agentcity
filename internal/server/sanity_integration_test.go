//go:build integration

package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	citysync "github.com/fortune710/agentcity/internal/sync"
)

// limitedAPI is a sync API with these limits and write limiters.
func limitedAPI(t *testing.T, limits Limits, writes, cityWrites Limiter) *syncAPI {
	t.Helper()
	base := newSyncAPI(t)
	core, logs := observer.New(zap.DebugLevel)
	srv := httptest.NewServer(NewHandler(Deps{
		Log: zap.New(core), Users: base.store, Cities: base.store, Sync: base.store, Limiter: openLimiter{},
		SessionSecret: []byte(strings.Repeat("s", 32)), Limits: limits, Writes: writes, CityWrites: cityWrites,
	}))
	t.Cleanup(srv.Close)
	base.url, base.logs = srv.URL, logs
	return base
}

// keyLimiter turns away the keys it names and records all it is asked about.
type keyLimiter struct {
	full  map[string]bool
	asked []string
}

func (l *keyLimiter) Allow(_ context.Context, key string) (time.Duration, error) {
	l.asked = append(l.asked, key)
	if l.full[key] {
		return 30 * time.Second, nil
	}
	return 0, nil
}

func inflate(d citysync.Document) citysync.Document {
	for key, b := range d.Buildings {
		b.Metrics.LOC, b.Metrics.Bytes = 10_000, 500
		d.Buildings[key] = b
	}
	return d
}

func rule(t *testing.T, answer map[string]any) string {
	t.Helper()
	failure, ok := answer["error"].(map[string]any)
	require.True(t, ok, "%v", answer)
	s, _ := failure["rule"].(string)
	return s
}

func TestImplausibleCitiesAreRefused(t *testing.T) {
	api := limitedAPI(t, Limits{}, nil, nil)

	status, answer := api.send(t, http.MethodPost, "/v1/cities", "owner", inflate(aDocument("a.go")))
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "more_lines_than_bytes", rule(t, answer))

	honest := aDocument("a.go")
	id := api.create(t, honest)
	status, answer = api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", patch(t, 1, honest, inflate(aDocument("a.go"))))
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "more_lines_than_bytes", rule(t, answer))
	version, _ := api.document(t, id)
	assert.EqualValues(t, 1, version, "nothing changed")

	refused := api.logs.FilterMessage("sanity.rejected").All()
	require.Len(t, refused, 2)
	fields := refused[1].ContextMap()
	assert.Equal(t, "more_lines_than_bytes", fields["rule"])
	assert.Equal(t, id, fields["city_id"])
	assert.NotContains(t, fields, "path")
}

func TestCitiesAndTheirSizeAreCapped(t *testing.T) {
	api := limitedAPI(t, Limits{CityLots: 2, UserCities: 1}, nil, nil)

	status, answer := api.send(t, http.MethodPost, "/v1/cities", "owner", aDocument("a.go", "b.go", "c.go"))
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "too_many_buildings", rule(t, answer))

	api.create(t, aDocument("a.go"))
	status, answer = api.send(t, http.MethodPost, "/v1/cities", "owner", aDocument("a.go"))
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "too_many_cities", rule(t, answer))
	status, _ = api.send(t, http.MethodPost, "/v1/cities", "editor", aDocument("a.go"))
	assert.Equal(t, http.StatusCreated, status, "the cap is each user's own")
}

func TestWritesAreLimitedByUserAndByCity(t *testing.T) {
	writes, cityWrites := &keyLimiter{full: map[string]bool{}}, &keyLimiter{full: map[string]bool{}}
	api := limitedAPI(t, Limits{}, writes, cityWrites)
	doc := aDocument("a.go")
	id := api.create(t, doc)
	change := patch(t, 1, doc, aDocument("a.go", "b.go"))

	user := "user:" + api.users["owner"].ID
	for _, full := range []struct {
		limiter *keyLimiter
		key     string
		scope   string
	}{{writes, user, "user"}, {cityWrites, "city:" + id, "city"}} {
		full.limiter.full[full.key] = true
		api.logs.TakeAll()
		status, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", change)
		assert.Equal(t, http.StatusTooManyRequests, status, full.scope)
		throttled := api.logs.FilterMessage("ratelimit.throttled").All()
		require.Len(t, throttled, 1)
		assert.Equal(t, full.scope, throttled[0].ContextMap()["scope"])
		delete(full.limiter.full, full.key)
	}
	status, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, "owner", change)
	assert.Equal(t, http.StatusOK, status)

	writes.full[user] = true
	status, _ = api.send(t, http.MethodPost, "/v1/cities", "owner", doc)
	assert.Equal(t, http.StatusTooManyRequests, status, "a first sync counts too")

	// Someone who may not write the city does not use up its limit.
	asked := len(cityWrites.asked)
	status, _ = api.send(t, http.MethodPatch, "/v1/cities/"+id, "stranger", change)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Len(t, cityWrites.asked, asked)
}
