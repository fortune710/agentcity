package server

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// anyCase compares names as GitHub does. The index on usernames uses it too.
func anyCase() *options.Collation { return &options.Collation{Locale: "en", Strength: 2} }

// UserByUsername finds who signed in under a GitHub login. A login can pass to
// someone else, so the account that used it last is the one meant.
func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	var user User
	err := s.db.Collection(usersCollection).FindOne(ctx, bson.M{"username": username},
		options.FindOne().SetCollation(anyCase()).SetSort(bson.M{"updatedAt": -1}),
	).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by name: %w", err)
	}
	return &user, nil
}

// Usernames returns the names of users by id.
func (s *Store) Usernames(ctx context.Context, userIDs []string) (map[string]string, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	cursor, err := s.db.Collection(usersCollection).Find(ctx, bson.M{"_id": bson.M{"$in": userIDs}},
		options.Find().SetProjection(bson.M{"username": 1}))
	if err != nil {
		return nil, fmt.Errorf("find usernames: %w", err)
	}
	var users []User
	if err := cursor.All(ctx, &users); err != nil {
		return nil, fmt.Errorf("find usernames: %w", err)
	}
	names := make(map[string]string, len(users))
	for _, u := range users {
		names[u.ID] = u.Username
	}
	return names, nil
}

// SetMember adds a member to a city, or changes their role.
func (s *Store) SetMember(ctx context.Context, cityID string, m Member) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	cities := s.db.Collection(citiesCollection)
	res, err := cities.UpdateOne(ctx, bson.M{"_id": cityID, "members.userId": m.UserID},
		bson.M{"$set": bson.M{"members.$.role": m.Role}})
	if err != nil {
		return fmt.Errorf("change member: %w", err)
	}
	if res.MatchedCount > 0 {
		return nil
	}
	last := "members." + strconv.Itoa(maxMembers-1)
	res, err = cities.UpdateOne(ctx,
		bson.M{"_id": cityID, "members.userId": bson.M{"$ne": m.UserID}, last: bson.M{"$exists": false}},
		bson.M{"$push": bson.M{"members": m}})
	if err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	if res.MatchedCount == 0 {
		return errTooManyMembers
	}
	return nil
}

// RemoveMember takes a member out of a city.
func (s *Store) RemoveMember(ctx context.Context, cityID, userID string) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	res, err := s.db.Collection(citiesCollection).UpdateOne(ctx, bson.M{"_id": cityID},
		bson.M{"$pull": bson.M{"members": bson.M{"userId": userID}}})
	if err != nil {
		return fmt.Errorf("remove member: %w", err)
	}
	if res.ModifiedCount == 0 {
		return ErrNotFound
	}
	return nil
}
