//go:build integration

package server

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
)

func TestUsersAndDeviceTokens(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)

	first, err := store.UpsertGitHubUser(ctx, GitHubProfile{ID: 7, Username: "ada", AvatarURL: "https://a/1"})
	require.NoError(t, err)
	again, err := store.UpsertGitHubUser(ctx, GitHubProfile{ID: 7, Username: "ada-l"})
	require.NoError(t, err)
	assert.Equal(t, first.ID, again.ID)
	assert.Equal(t, "ada-l", again.Username)
	assert.Regexp(t, `^usr_[0-9a-f]{24}$`, first.ID)

	require.NoError(t, store.AddDeviceToken(ctx, first.ID, "hash-a"))
	require.NoError(t, store.AddDeviceToken(ctx, first.ID, "hash-b"))
	require.NoError(t, store.RevokeDeviceToken(ctx, first.ID, "hash-a"))
	_, err = store.UserByTokenHash(ctx, "hash-a")
	require.ErrorIs(t, err, ErrNotFound)
	found, err := store.UserByTokenHash(ctx, "hash-b")
	require.NoError(t, err)
	assert.Equal(t, first.ID, found.ID)
	require.ErrorIs(t, store.AddDeviceToken(ctx, "usr_missing", "h"), ErrNotFound)

	for i := range maxDeviceTokens + 1 {
		require.NoError(t, store.AddDeviceToken(ctx, first.ID, fmt.Sprint("t", i)))
	}
	_, err = store.UserByTokenHash(ctx, "hash-b")
	require.ErrorIs(t, err, ErrNotFound, "the oldest tokens are dropped")
}

func TestCitiesDefaultToPrivateAndSelfReported(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	repo, sha := "https://github.com/ada/shop", "abc123"

	withGit := &City{OwnerID: "usr_1", Name: "shop", Repo: &repo, CommitSHA: &sha}
	require.NoError(t, store.CreateCity(ctx, withGit))
	plain := &City{OwnerID: "usr_1", Name: "notes"}
	require.NoError(t, store.CreateCity(ctx, plain))

	for _, c := range []*City{withGit, plain} {
		got, err := store.City(ctx, c.ID)
		require.NoError(t, err)
		assert.Regexp(t, `^cty_[0-9a-f]{24}$`, got.ID)
		assert.Equal(t, VisibilityPrivate, got.Visibility)
		assert.Equal(t, VerificationSelfReported, got.Verification)
		assert.Equal(t, int64(1), got.Version)
		assert.Equal(t, c.Repo, got.Repo)
		assert.Equal(t, c.CommitSHA, got.CommitSHA)
	}
	var raw bson.M
	require.NoError(t, store.db.Collection("cities").FindOne(ctx, bson.M{"_id": plain.ID}).Decode(&raw))
	for _, field := range []string{"repo", "commitSha"} {
		value, present := raw[field]
		assert.True(t, present, field)
		assert.Nil(t, value, field)
	}
	_, err := store.City(ctx, "cty_missing")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestTwentyThousandBuildings(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	const total = 20000
	docs := make([]BuildingDoc, total)
	for i := range docs {
		id, path := fmt.Sprintf("b_%05d", i), fmt.Sprintf("src/pkg/file_%05d.go", i)
		docs[i] = BuildingDoc{
			CityID: "cty_big", Rev: "r1", Gen: 1, BuildingID: id,
			Building: city.Building{ID: id, Path: &path, DistrictID: "dst_src", LotStatus: "occupied"},
			Metrics:  BuildingMetrics{LOC: i, Bytes: int64(i) * 30, Language: "go", Tier: "house"},
		}
	}
	require.NoError(t, store.PutBuildings(ctx, docs))
	require.NoError(t, store.PutBuildings(ctx, docs[:10]), "putting again replaces")

	var after string
	seen := 0
	for {
		page, err := store.Buildings(ctx, "cty_big", "r1", after, 5000)
		require.NoError(t, err)
		if len(page) == 0 {
			break
		}
		seen += len(page)
		after = page[len(page)-1].BuildingID
	}
	assert.Equal(t, total, seen)

	// A second set lies beside the first, which is still there to be read.
	next := docs[2]
	next.Rev, next.Gen = "r2", 2
	require.NoError(t, store.PutBuildings(ctx, []BuildingDoc{next}))
	page, err := store.Buildings(ctx, "cty_big", "r2", "", 5)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, "src/pkg/file_00002.go", *page[0].Building.Path)
	assert.Equal(t, 2, page[0].Metrics.LOC)

	require.NoError(t, store.PruneBuildings(ctx, "cty_big", 2))
	page, err = store.Buildings(ctx, "cty_big", "r1", "", 1)
	require.NoError(t, err)
	assert.Empty(t, page)
	require.NoError(t, store.DiscardBuildings(ctx, "cty_big", "r2"))
	page, err = store.Buildings(ctx, "cty_big", "r2", "", 1)
	require.NoError(t, err)
	assert.Empty(t, page)
}

func TestMetricsAndVersionsKeepHistory(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	one, two := "sha1", "sha2"
	metric := func(sha *string, loc int) Metric {
		return Metric{CityID: "cty_m", CommitSHA: sha, BuildingID: "b_1", Values: BuildingMetrics{LOC: loc}}
	}
	require.NoError(t, store.RecordMetrics(ctx, []Metric{metric(&one, 10)}))
	require.NoError(t, store.RecordMetrics(ctx, []Metric{metric(&two, 20), metric(&one, 11)}))
	require.NoError(t, store.RecordMetrics(ctx, nil))
	history, err := store.MetricHistory(ctx, "cty_m", "b_1")
	require.NoError(t, err)
	require.Len(t, history, 2, "one entry for each commit")
	assert.ElementsMatch(t, []int{11, 20}, []int{history[0].Values.LOC, history[1].Values.LOC})

	_, err = store.LatestVersion(ctx, "cty_m")
	require.ErrorIs(t, err, ErrNotFound)
	for _, n := range []int64{1, 2} {
		require.NoError(t, store.AppendVersion(ctx, CityVersion{CityID: "cty_m", Version: n, LayoutHash: fmt.Sprint("h", n)}))
	}
	latest, err := store.LatestVersion(ctx, "cty_m")
	require.NoError(t, err)
	assert.Equal(t, int64(2), latest.Version)
	assert.False(t, latest.CreatedAt.IsZero())
}

func TestQueriesAreLoggedWithTheRequest(t *testing.T) {
	store := testStore(t)
	core, logs := observer.New(zap.DebugLevel)
	ctx := logging.WithRequestID(logging.IntoContext(context.Background(), zap.New(core)), "req-1")

	_, err := store.City(ctx, "cty_secretvalue")
	require.ErrorIs(t, err, ErrNotFound)

	entries := logs.FilterMessage("server.mongo_query").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	assert.Equal(t, "find", fields["command_name"])
	assert.Equal(t, "req-1", fields["request_id"])
	assert.Contains(t, fields, "duration_ms")
	assert.NotContains(t, fmt.Sprint(fields), "secretvalue", "query documents are not logged")
}

func TestConnectFailsWithoutAServer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := Connect(ctx, "mongodb://127.0.0.1:1/", "x")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "password")
	_, err = Connect(context.Background(), "mongodb://user:password@[bad", "x")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "password", "the connection string holds credentials")
}

func TestWritersThatArriveTogetherLeaveOneEntryEach(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	sha := "sha1"
	metrics := make([]Metric, 500)
	for i := range metrics {
		metrics[i] = Metric{CityID: "cty_race", BuildingID: fmt.Sprintf("b_%03d", i), CommitSHA: &sha}
		if i%2 == 0 {
			metrics[i].CommitSHA = nil // without git
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = store.RecordMetrics(ctx, metrics)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	count, err := store.db.Collection(metricsCollection).CountDocuments(ctx, bson.M{"cityId": "cty_race"})
	require.NoError(t, err)
	assert.Equal(t, int64(500), count)
}

func TestAVersionCannotBeRecordedTwice(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	v := CityVersion{CityID: "cty_v", Version: 1, LayoutHash: "first"}
	require.NoError(t, store.AppendVersion(ctx, v))
	v.LayoutHash = "second"
	require.ErrorIs(t, store.AppendVersion(ctx, v), ErrConflict)
	latest, err := store.LatestVersion(ctx, "cty_v")
	require.NoError(t, err)
	assert.Equal(t, "first", latest.LayoutHash)
}

func TestAWebSessionEndsByItself(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	user, err := store.UpsertGitHubUser(ctx, GitHubProfile{ID: 1, Username: "octocat"})
	require.NoError(t, err)
	signedIn := func(hash string) bool {
		found, err := store.UserByTokenHash(ctx, hash)
		if err != nil {
			require.ErrorIs(t, err, ErrNotFound)
			return false
		}
		return found.ID == user.ID
	}
	later := time.Now().Add(time.Hour)
	require.NoError(t, store.AddDeviceToken(ctx, user.ID, "device"))
	require.NoError(t, store.AddWebSession(ctx, user.ID, "browser", later))
	require.NoError(t, store.AddWebSession(ctx, user.ID, "ended", time.Now().Add(-time.Second)))
	assert.True(t, signedIn("browser"))
	assert.False(t, signedIn("ended"))

	require.NoError(t, store.RevokeDeviceToken(ctx, user.ID, "browser"))
	assert.False(t, signedIn("browser"))
	assert.True(t, signedIn("device"))

	for i := range maxWebSessions + 1 {
		require.NoError(t, store.AddWebSession(ctx, user.ID, fmt.Sprint("web", i), later))
	}
	assert.False(t, signedIn("web0"), "the oldest makes room")
	assert.True(t, signedIn("web1"))
	assert.True(t, signedIn("device"), "browsers do not push devices out")
	require.ErrorIs(t, store.AddWebSession(ctx, "usr_nobody", "x", later), ErrNotFound)
}
