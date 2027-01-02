//go:build integration

package server

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestEnsureIndexesCreatesEveryCollectionAndIndex(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	require.NoError(t, store.EnsureIndexes(ctx), "running again changes nothing")

	type index struct {
		keys   bson.D
		unique bool
	}
	asc := func(names ...string) (keys bson.D) {
		for _, n := range names {
			keys = append(keys, bson.E{Key: n, Value: int32(1)})
		}
		return keys
	}
	want := map[string][]index{
		"users":         {{asc("githubId"), true}, {asc("deviceTokens.hash"), false}, {asc("webSessions.hash"), false}, {asc("username"), false}},
		"cities":        {{asc("ownerId"), false}},
		"buildings":     {{asc("cityId", "rev", "buildingId"), true}},
		"metrics":       {{asc("cityId", "commitSha", "buildingId"), true}, {asc("cityId", "buildingId", "recordedAt"), false}},
		"city_versions": {{bson.D{{Key: "cityId", Value: int32(1)}, {Key: "version", Value: int32(-1)}}, true}},
	}
	for collection, indexes := range want {
		specs, err := store.db.Collection(collection).Indexes().ListSpecifications(ctx)
		require.NoError(t, err)
		var got []index
		for _, spec := range specs {
			if spec.Name == "_id_" {
				continue
			}
			var keys bson.D
			require.NoError(t, bson.Unmarshal(spec.KeysDocument, &keys))
			got = append(got, index{keys, spec.Unique != nil && *spec.Unique})
		}
		assert.ElementsMatch(t, indexes, got, collection)
	}
}
