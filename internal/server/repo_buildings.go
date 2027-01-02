package server

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// batchSize is how many documents one bulk write carries.
const batchSize = 1000

// bulkWrite sends models in batches, each with its own time limit.
func (s *Store) bulkWrite(ctx context.Context, collection string, models []mongo.WriteModel) error {
	for start := 0; start < len(models); start += batchSize {
		batch := models[start:min(start+batchSize, len(models))]
		ctx, cancel := bound(ctx)
		_, err := s.db.Collection(collection).BulkWrite(ctx, batch, options.BulkWrite().SetOrdered(false))
		cancel()
		if err != nil {
			return fmt.Errorf("write %s: %w", collection, err)
		}
	}
	return nil
}

// PutBuildings creates or replaces buildings.
func (s *Store) PutBuildings(ctx context.Context, docs []BuildingDoc) error {
	models := make([]mongo.WriteModel, len(docs))
	for i, d := range docs {
		models[i] = mongo.NewReplaceOneModel().SetUpsert(true).
			SetFilter(bson.M{"cityId": d.CityID, "buildingId": d.BuildingID}).
			SetReplacement(d)
	}
	return s.bulkWrite(ctx, buildingsCollection, models)
}

// DeleteBuildings removes buildings of a city.
func (s *Store) DeleteBuildings(ctx context.Context, cityID string, buildingIDs []string) error {
	if len(buildingIDs) == 0 {
		return nil // an empty list is sent as null, which the database refuses
	}
	ctx, cancel := bound(ctx)
	defer cancel()
	_, err := s.db.Collection(buildingsCollection).DeleteMany(ctx,
		bson.M{"cityId": cityID, "buildingId": bson.M{"$in": buildingIDs}})
	if err != nil {
		return fmt.Errorf("delete buildings: %w", err)
	}
	return nil
}

// Buildings returns up to limit buildings of a city whose ids follow after.
func (s *Store) Buildings(ctx context.Context, cityID, after string, limit int) ([]BuildingDoc, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	cursor, err := s.db.Collection(buildingsCollection).Find(ctx,
		bson.M{"cityId": cityID, "buildingId": bson.M{"$gt": after}},
		options.Find().SetSort(bson.D{{Key: "buildingId", Value: 1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, fmt.Errorf("find buildings: %w", err)
	}
	var docs []BuildingDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("read buildings: %w", err)
	}
	return docs, nil
}
