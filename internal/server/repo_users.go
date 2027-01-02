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

// maxDeviceTokens is how many devices stay signed in; the oldest drop off.
const maxDeviceTokens = 20

// maxWebSessions is the same for browsers, which are counted apart so that
// signing in on the website never signs a device out.
const maxWebSessions = 10

// UpsertGitHubUser creates the user for a GitHub account or refreshes its name.
func (s *Store) UpsertGitHubUser(ctx context.Context, p GitHubProfile) (*User, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	now := time.Now().UTC()
	var user User
	err := s.db.Collection(usersCollection).FindOneAndUpdate(ctx,
		bson.M{"githubId": p.ID},
		bson.M{
			"$set":         bson.M{"username": p.Username, "avatarUrl": p.AvatarURL, "updatedAt": now},
			"$setOnInsert": bson.M{"_id": newID("usr_"), "createdAt": now},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&user)
	if err != nil {
		return nil, fmt.Errorf("upsert user: %w", err)
	}
	return &user, nil
}

// AddDeviceToken records a signed-in device by the hash of its token.
func (s *Store) AddDeviceToken(ctx context.Context, userID, hash string) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	token := DeviceToken{Hash: hash, CreatedAt: time.Now().UTC()}
	result, err := s.db.Collection(usersCollection).UpdateByID(ctx, userID, bson.M{
		"$push": bson.M{"deviceTokens": bson.M{"$each": []DeviceToken{token}, "$slice": -maxDeviceTokens}},
	})
	if err != nil {
		return fmt.Errorf("add device token: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// AddWebSession records a signed-in browser until expires.
func (s *Store) AddWebSession(ctx context.Context, userID, hash string, expires time.Time) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	session := WebSession{Hash: hash, ExpiresAt: expires.UTC()}
	result, err := s.db.Collection(usersCollection).UpdateByID(ctx, userID, bson.M{
		"$push": bson.M{"webSessions": bson.M{"$each": []WebSession{session}, "$slice": -maxWebSessions}},
	})
	if err != nil {
		return fmt.Errorf("add web session: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeDeviceToken signs one device or browser out.
func (s *Store) RevokeDeviceToken(ctx context.Context, userID, hash string) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	_, err := s.db.Collection(usersCollection).UpdateByID(ctx, userID,
		bson.M{"$pull": bson.M{"deviceTokens": bson.M{"hash": hash}, "webSessions": bson.M{"hash": hash}}})
	if err != nil {
		return fmt.Errorf("revoke device token: %w", err)
	}
	return nil
}

// UserByTokenHash returns the user that the token belongs to.
func (s *Store) UserByTokenHash(ctx context.Context, hash string) (*User, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	var user User
	live := bson.M{"hash": hash, "expiresAt": bson.M{"$gt": time.Now().UTC()}}
	err := s.db.Collection(usersCollection).FindOne(ctx, bson.M{"$or": bson.A{
		bson.M{"deviceTokens.hash": hash}, bson.M{"webSessions": bson.M{"$elemMatch": live}},
	}}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by token: %w", err)
	}
	return &user, nil
}
