//go:build integration

package server

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheRedisLimiterCountsPerClientAndPerWindow(t *testing.T) {
	ctx := context.Background()
	client, err := openRedis(ctx, redisURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	limiter := redisLimiter{client: client, limit: 2, window: 300 * time.Millisecond}
	key := newID("test_")

	for range 2 {
		wait, err := limiter.Allow(ctx, key)
		require.NoError(t, err)
		assert.Zero(t, wait)
	}
	wait, err := limiter.Allow(ctx, key)
	require.NoError(t, err)
	assert.Positive(t, wait)
	assert.LessOrEqual(t, wait, time.Second)

	other, err := limiter.Allow(ctx, newID("test_"))
	require.NoError(t, err)
	assert.Zero(t, other, "another client has its own count")

	require.Eventually(t, func() bool {
		wait, err := limiter.Allow(ctx, key)
		return err == nil && wait == 0
	}, 3*time.Second, 100*time.Millisecond, "the window never ended")

	require.NoError(t, client.Close())
	_, err = limiter.Allow(ctx, key)
	assert.Error(t, err)
}
