package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AppendVersion records an accepted change. It returns ErrConflict when that
// version of the city has been recorded already.
func (s *Store) AppendVersion(ctx context.Context, v CityVersion) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	v.CreatedAt = time.Now().UTC()
	if _, err := s.db.Collection(versionsCollection).InsertOne(ctx, v); mongo.IsDuplicateKeyError(err) {
		return ErrConflict
	} else if err != nil {
		return fmt.Errorf("append city version: %w", err)
	}
	return nil
}

// LatestVersion returns the newest recorded change of a city.
func (s *Store) LatestVersion(ctx context.Context, cityID string) (*CityVersion, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	var v CityVersion
	err := s.db.Collection(versionsCollection).FindOne(ctx, bson.M{"cityId": cityID},
		options.FindOne().SetSort(bson.D{{Key: "version", Value: -1}})).Decode(&v)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find city version: %w", err)
	}
	return &v, nil
}
