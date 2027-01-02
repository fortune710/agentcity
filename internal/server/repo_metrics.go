package server

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// RecordMetrics keeps one entry for each building and commit.
func (s *Store) RecordMetrics(ctx context.Context, metrics []Metric) error {
	now := time.Now().UTC()
	models := make([]mongo.WriteModel, len(metrics))
	for i, m := range metrics {
		models[i] = mongo.NewUpdateOneModel().SetUpsert(true).
			SetFilter(bson.M{"cityId": m.CityID, "commitSha": m.CommitSHA, "buildingId": m.BuildingID}).
			SetUpdate(bson.M{"$set": bson.M{"values": m.Values, "recordedAt": now}})
	}
	return s.bulkWrite(ctx, metricsCollection, models)
}

// MetricHistory returns what a building measured, oldest first.
func (s *Store) MetricHistory(ctx context.Context, cityID, buildingID string) ([]Metric, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	cursor, err := s.db.Collection(metricsCollection).Find(ctx,
		bson.M{"cityId": cityID, "buildingId": buildingID},
		options.Find().SetSort(bson.D{{Key: "recordedAt", Value: 1}}))
	if err != nil {
		return nil, fmt.Errorf("find metrics: %w", err)
	}
	var history []Metric
	if err := cursor.All(ctx, &history); err != nil {
		return nil, fmt.Errorf("read metrics: %w", err)
	}
	return history, nil
}
