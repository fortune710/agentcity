//go:build integration

package server

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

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
