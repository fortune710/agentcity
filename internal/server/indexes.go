package server

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

const (
	usersCollection     = "users"
	citiesCollection    = "cities"
	buildingsCollection = "buildings"
	metricsCollection   = "metrics"
	versionsCollection  = "city_versions"
)

func indexModels() map[string][]mongo.IndexModel {
	index := func(keys ...bson.E) mongo.IndexModel { return mongo.IndexModel{Keys: bson.D(keys)} }
	unique := func(keys ...bson.E) mongo.IndexModel {
		model := index(keys...)
		model.Options = options.Index().SetUnique(true)
		return model
	}
	asc := func(name string) bson.E { return bson.E{Key: name, Value: 1} }
	byName := index(asc("username"))
	byName.Options = options.Index().SetCollation(anyCase())
	return map[string][]mongo.IndexModel{
		usersCollection:     {unique(asc("githubId")), index(asc("deviceTokens.hash")), index(asc("webSessions.hash")), byName},
		citiesCollection:    {index(asc("ownerId"))},
		buildingsCollection: {unique(asc("cityId"), asc("rev"), asc("buildingId"))},
		// One entry for each building and commit, and one of each version, even
		// when two writers arrive together. A building's history is read in the
		// order it was recorded.
		metricsCollection: {
			unique(asc("cityId"), asc("commitSha"), asc("buildingId")),
			index(asc("cityId"), asc("buildingId"), asc("recordedAt")),
		},
		versionsCollection: {unique(asc("cityId"), bson.E{Key: "version", Value: -1})},
	}
}

// EnsureIndexes creates the collections and indexes that are missing.
func (s *Store) EnsureIndexes(ctx context.Context) error {
	start := time.Now()
	ctx, cancel := bound(ctx)
	defer cancel()
	for collection, models := range indexModels() {
		if _, err := s.db.Collection(collection).Indexes().CreateMany(ctx, models); err != nil {
			return fmt.Errorf("create %s indexes: %w", collection, err)
		}
	}
	logging.FromContext(ctx).Info("server.mongo_indexes_ensured",
		zap.String("event", "server.mongo_indexes_ensured"),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()))
	return nil
}
