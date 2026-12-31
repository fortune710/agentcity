package logging

import (
	"context"
	"sync"

	"go.uber.org/zap"
)

type ctxKey int

const (
	loggerKey ctxKey = iota
	requestIDKey
	traceIDKey
	spanIDKey
	sessionIDKey
	cityIDKey
)

var (
	defaultMu     sync.RWMutex
	defaultLogger = zap.NewNop()
	defaultSet    bool
	defaultInst   *Instance
)

// L returns the process-wide logger.
func L() *zap.Logger {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultLogger
}

// SetDefault replaces the process-wide logger.
func SetDefault(l *zap.Logger) {
	if l == nil {
		l = zap.NewNop()
	}
	defaultMu.Lock()
	defaultLogger = l
	defaultSet = true
	defaultMu.Unlock()
}

// HasDefault reports whether SetDefault or Init has installed a logger.
func HasDefault() bool {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultSet
}

// ResetDefault restores the nop logger and clears the installed-default flag.
func ResetDefault() {
	defaultMu.Lock()
	defaultLogger = zap.NewNop()
	defaultSet = false
	defaultInst = nil
	defaultMu.Unlock()
}

// ResetDefaultForTest restores the process logger to its unset state.
func ResetDefaultForTest() {
	ResetDefault()
}

// IntoContext stores logger on ctx.
func IntoContext(ctx context.Context, logger *zap.Logger) context.Context {
	if ctx == nil {
		ctx = context.TODO()
	}
	return context.WithValue(ctx, loggerKey, logger)
}

// WithRequestID stores request_id on ctx.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// WithTrace stores trace_id and span_id on ctx.
func WithTrace(ctx context.Context, traceID, spanID string) context.Context {
	ctx = context.WithValue(ctx, traceIDKey, traceID)
	return context.WithValue(ctx, spanIDKey, spanID)
}

// WithSessionID stores session_id on ctx.
func WithSessionID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, sessionIDKey, id)
}

// WithCityID stores city_id on ctx.
func WithCityID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, cityIDKey, id)
}

// FromContext returns the ctx logger (or L()) with canonical IDs attached.
func FromContext(ctx context.Context) *zap.Logger {
	logger := L()
	if ctx != nil {
		if v, ok := ctx.Value(loggerKey).(*zap.Logger); ok && v != nil {
			logger = v
		}
		logger = withCtxString(ctx, logger, requestIDKey, "request_id")
		logger = withCtxString(ctx, logger, traceIDKey, "trace_id")
		logger = withCtxString(ctx, logger, spanIDKey, "span_id")
		logger = withCtxString(ctx, logger, sessionIDKey, "session_id")
		logger = withCtxString(ctx, logger, cityIDKey, "city_id")
	}
	return logger
}

func withCtxString(ctx context.Context, logger *zap.Logger, key ctxKey, field string) *zap.Logger {
	if v, ok := ctx.Value(key).(string); ok && v != "" {
		return logger.With(zap.String(field, v))
	}
	return logger
}
