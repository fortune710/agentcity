package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// ErrNotFound reports that no such document exists.
var ErrNotFound = errors.New("not found")

// ErrConflict reports that somebody else got there first.
var ErrConflict = errors.New("conflict")

// operationTimeout bounds every call to the database.
const operationTimeout = 10 * time.Second

// Store reads and writes the server's collections.
type Store struct {
	client *mongo.Client
	db     *mongo.Database
}

// Connect opens database at uri and checks that it answers.
func Connect(ctx context.Context, uri, database string) (*Store, error) {
	opts := options.Client().ApplyURI(uri).
		SetBSONOptions(&options.BSONOptions{UseJSONStructTags: true}).
		SetMonitor(queryLog())
	// The driver quotes the connection string, which holds credentials.
	if opts.Validate() != nil {
		return nil, errors.New("connect to mongodb: invalid connection string")
	}
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, errors.New("connect to mongodb: invalid client settings")
	}
	s := &Store{client: client, db: client.Database(database)}
	if err := s.Ping(ctx); err != nil {
		_ = s.Close(ctx)
		return nil, err
	}
	return s, nil
}

// Ping reports whether the primary answers.
func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	if err := s.client.Ping(ctx, readpref.Primary()); err != nil {
		return fmt.Errorf("ping mongodb: %w", err)
	}
	return nil
}

// Close disconnects, waiting for operations in progress until ctx ends.
func (s *Store) Close(ctx context.Context) error {
	if err := s.client.Disconnect(ctx); err != nil {
		return fmt.Errorf("disconnect from mongodb: %w", err)
	}
	return nil
}

func bound(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, operationTimeout)
}

// queryLog logs the name and duration of every command, with the fields of the
// request that ran it. Commands and replies hold user data and are left out.
func queryLog() *event.CommandMonitor {
	record := func(ctx context.Context, e event.CommandFinishedEvent, failed bool) {
		logging.FromContext(ctx).Debug("server.mongo_query",
			zap.String("event", "server.mongo_query"),
			zap.String("command_name", e.CommandName),
			zap.Int64("duration_ms", e.Duration.Milliseconds()),
			zap.Bool("failed", failed))
	}
	return &event.CommandMonitor{
		Succeeded: func(ctx context.Context, e *event.CommandSucceededEvent) { record(ctx, e.CommandFinishedEvent, false) },
		Failed:    func(ctx context.Context, e *event.CommandFailedEvent) { record(ctx, e.CommandFinishedEvent, true) },
	}
}
