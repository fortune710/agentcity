package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// CreateCity stores a new city and gives it an id unless it has one. Every new
// city is private and self-reported, whatever c says.
func (s *Store) CreateCity(ctx context.Context, c *City) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	if c.ID == "" {
		c.ID = newID("cty_")
	}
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

// CountCities says how many cities ownerID owns.
func (s *Store) CountCities(ctx context.Context, ownerID string) (int, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	n, err := s.db.Collection(citiesCollection).CountDocuments(ctx, bson.M{"ownerId": ownerID})
	if err != nil {
		return 0, fmt.Errorf("count cities: %w", err)
	}
	return int(n), nil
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

// SetVisibility changes who can see a city. It is not a change to its content,
// so the version stays, and a sync in progress does not undo it.
func (s *Store) SetVisibility(ctx context.Context, id, visibility string) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	res, err := s.db.Collection(citiesCollection).UpdateByID(ctx, id,
		bson.M{"$set": bson.M{"visibility": visibility, "updatedAt": time.Now().UTC()}})
	if err != nil {
		return fmt.Errorf("set visibility: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// lockTime is longer than any change takes, and short enough that a server
// that died does not block a city for long.
const lockTime = 30 * time.Second

// LockCity reserves the next change of a city for one writer. It returns
// ErrConflict when the city is no longer at version, or another is writing it.
func (s *Store) LockCity(ctx context.Context, id string, version int64) (string, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	token, now := newID(""), time.Now().UTC()
	res, err := s.db.Collection(citiesCollection).UpdateOne(ctx,
		bson.M{"_id": id, "version": version, "$or": bson.A{
			bson.M{"lockedUntil": nil}, bson.M{"lockedUntil": bson.M{"$lt": now}},
		}},
		bson.M{"$set": bson.M{"lockToken": token, "lockedUntil": now.Add(lockTime)}})
	if err != nil {
		return "", fmt.Errorf("lock city: %w", err)
	}
	if res.MatchedCount == 0 {
		return "", ErrConflict
	}
	return token, nil
}

// UnlockCity gives up a lock without changing anything. A lock that cannot be
// removed expires by itself, so there is nothing to report.
func (s *Store) UnlockCity(ctx context.Context, id, token string) {
	ctx, cancel := bound(context.WithoutCancel(ctx))
	defer cancel()
	_, _ = s.db.Collection(citiesCollection).UpdateOne(ctx, bson.M{"_id": id, "lockToken": token},
		bson.M{"$unset": bson.M{"lockToken": "", "lockedUntil": ""}})
}

// CommitCity stores the new state of a locked city as its next version. It
// returns ErrConflict when the lock expired and another writer took over.
func (s *Store) CommitCity(ctx context.Context, c *City, token string) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	c.UpdatedAt = time.Now().UTC()
	res, err := s.db.Collection(citiesCollection).UpdateOne(ctx, bson.M{"_id": c.ID, "lockToken": token},
		bson.M{
			"$set": bson.M{
				"name": c.Name, "repo": c.Repo, "commitSha": c.CommitSHA, "grid": c.Grid,
				"districts": c.Districts, "overrides": c.Overrides, "layoutHash": c.LayoutHash,
				"metricsHash": c.MetricsHash, "buildingCount": c.BuildingCount, "updatedAt": c.UpdatedAt,
				"rev": c.Rev, "lots": c.Lots, "version": c.Version + 1,
			},
			"$unset": bson.M{"lockToken": "", "lockedUntil": ""},
		})
	if err != nil {
		return fmt.Errorf("commit city: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrConflict
	}
	c.Version++
	return nil
}
