//go:build integration

package server

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// freePort returns a port that nothing listens on.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func TestRunServesUntilItIsToldToStop(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	cfg := Config{Port: freePort(t), MongoURI: mongoURI, MongoDatabase: "run_test", RedisURL: redisURL}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, cfg, zap.New(core)) }()

	require.Eventually(t, func() bool { return Healthcheck(context.Background(), cfg.Port) == nil },
		20*time.Second, 50*time.Millisecond)
	assert.Equal(t, 1, logs.FilterMessage("server.started").Len())

	cancel()
	require.NoError(t, <-done)
	assert.Equal(t, 1, logs.FilterMessage("server.stopped").Len())
	require.Error(t, Healthcheck(context.Background(), cfg.Port))
}

func TestRunReportsWhatItCannotReach(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	log := zap.NewNop()
	err := Run(ctx, Config{MongoURI: "mongodb://127.0.0.1:1", MongoDatabase: "x", RedisURL: redisURL}, log)
	require.ErrorContains(t, err, "mongodb")

	err = Run(context.Background(), Config{
		MongoURI: mongoURI, MongoDatabase: "x", RedisURL: "redis://:hunter2@127.0.0.1:1",
	}, log)
	require.ErrorContains(t, err, "redis")
	assert.NotContains(t, err.Error(), "hunter2")
	err = Run(context.Background(), Config{MongoURI: mongoURI, MongoDatabase: "x", RedisURL: "hunter2://"}, log)
	require.ErrorContains(t, err, "REDIS_URL")
	assert.NotContains(t, err.Error(), "hunter2")

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	_, port, err := net.SplitHostPort(l.Addr().String())
	require.NoError(t, err)
	busy, err := strconv.Atoi(port)
	require.NoError(t, err)
	err = Run(context.Background(), Config{Port: busy, MongoURI: mongoURI, MongoDatabase: "x", RedisURL: redisURL}, log)
	require.ErrorContains(t, err, fmt.Sprint(busy))
}
