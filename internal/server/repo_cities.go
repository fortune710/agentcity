package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// CreateCity stores a new city and gives it an id. Every new city is private
// and self-reported, whatever c says.
func (s *Store) CreateCity(ctx context.Context, c *City) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	c.ID = newID("cty_")
	c.Visibility, c.Verification, c.Version = VisibilityPrivate, VerificationSelfReported, 1
	c.CreatedAt = time.Now().UTC()
	c.UpdatedAt = c.CreatedAt
	if c.Members == nil {
		c.Members = []Member{}
	}
	if _, err := s.db.Collection(citiesCollection).InsertOne(ctx, c); err != nil {
		return fmt.Errorf("create city: %w", err)
	}
	return nil
}

// City returns the city with id.
func (s *Store) City(ctx context.Context, id string) (*City, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	var c City
	err := s.db.Collection(citiesCollection).FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find city: %w", err)
	}
	return &c, nil
}
