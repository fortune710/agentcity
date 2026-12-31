package logging_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestContextPropagationAddsCanonicalIDs(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	ctx := context.Background()
	ctx = logging.IntoContext(ctx, logger)
	ctx = logging.WithRequestID(ctx, "req-9")
	ctx = logging.WithTrace(ctx, "trace-9", "span-9")
	ctx = logging.WithSessionID(ctx, "sess-9")
	ctx = logging.WithCityID(ctx, "city-9")

	logging.FromContext(ctx).Info("handled", zap.String("event", "localserver.started"))

	require.Equal(t, 1, logs.Len())
	got := map[string]string{}
	for _, f := range logs.All()[0].Context {
		got[f.Key] = f.String
	}
	assert.Equal(t, "req-9", got["request_id"])
	assert.Equal(t, "trace-9", got["trace_id"])
	assert.Equal(t, "span-9", got["span_id"])
	assert.Equal(t, "sess-9", got["session_id"])
	assert.Equal(t, "city-9", got["city_id"])
}

func TestFromContextFallsBackToDefaultLogger(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	logging.FromContext(context.Background()).Info("fallback")
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, "fallback", logs.All()[0].Message)
}
