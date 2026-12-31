package logging_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestNewAttachesCanonicalPlatformFields(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	dir := t.TempDir()
	inst, err := logging.New(logging.Options{
		Level:      "debug",
		LogDir:     dir,
		CLIVersion: "1.2.3",
		UserID:     "user-abc",
		SessionID:  "sess-1",
		ExtraCore:  core,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inst.Shutdown(context.Background()) })

	inst.Logger.Info("scan finished",
		zap.String("event", "scanner.completed"),
		zap.String("request_id", "req-1"),
		zap.String("trace_id", "tr-1"),
		zap.String("span_id", "sp-1"),
		zap.String("city_id", "city-1"),
		zap.String("building_id", "bldg-1"),
		zap.Int64("duration_ms", 42),
	)

	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	fields := fieldMap(entry)
	assert.Equal(t, "scanner.completed", fields["event"])
	assert.Equal(t, "req-1", fields["request_id"])
	assert.Equal(t, "tr-1", fields["trace_id"])
	assert.Equal(t, "sp-1", fields["span_id"])
	assert.Equal(t, "sess-1", fields["session_id"])
	assert.Equal(t, "user-abc", fields["user_id"])
	assert.Equal(t, "city-1", fields["city_id"])
	assert.Equal(t, "bldg-1", fields["building_id"])
	assert.Equal(t, "1.2.3", fields["cli_version"])
	assert.Equal(t, runtime.GOOS, fields["os"])
	assert.NotEmpty(t, fields["os_version"])
	assert.Equal(t, runtime.GOARCH, fields["arch"])
	assert.Equal(t, runtime.Version(), fields["go_version"])
	assert.EqualValues(t, 42, fields["duration_ms"])
}

func TestLevelFilteringDropsLowerSeverity(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	inst, err := logging.New(logging.Options{
		Level:     "warn",
		LogDir:    t.TempDir(),
		ExtraCore: core,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inst.Shutdown(context.Background()) })

	inst.Logger.Debug("debug")
	inst.Logger.Info("info")
	inst.Logger.Warn("warn")
	inst.Logger.Error("error")

	msgs := make([]string, 0, logs.Len())
	for _, e := range logs.All() {
		msgs = append(msgs, e.Message)
	}
	assert.Equal(t, []string{"warn", "error"}, msgs)
}

func TestSamplingDropsBurstDuplicates(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	inst, err := logging.New(logging.Options{
		Level:              "info",
		LogDir:             t.TempDir(),
		ExtraCore:          core,
		SamplingInitial:    2,
		SamplingThereafter: 100,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inst.Shutdown(context.Background()) })

	for i := 0; i < 50; i++ {
		inst.Logger.Info("burst", zap.String("event", "watcher.event_processed"))
	}
	assert.Less(t, logs.Len(), 50)
	assert.GreaterOrEqual(t, logs.Len(), 2)
}

func TestRotatingFileSinkWritesJSON(t *testing.T) {
	dir := t.TempDir()
	inst, err := logging.New(logging.Options{
		Level:      "info",
		LogDir:     dir,
		CLIVersion: "dev",
	})
	require.NoError(t, err)
	inst.Logger.Info("hello file", zap.String("event", "cli.command_completed"))
	require.NoError(t, inst.Shutdown(context.Background()))

	path := filepath.Join(dir, "agentcity.log")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"event":"cli.command_completed"`)
	assert.Contains(t, string(data), `"cli_version":"dev"`)
	assert.Equal(t, path, logging.LogFilePath(dir))
}

func TestDefaultLogDirUsesUserConfig(t *testing.T) {
	path, err := logging.DefaultLogDir()
	require.NoError(t, err)
	assert.Contains(t, path, filepath.Join(".config", "agentcity", "logs"))
}

func TestInspectLogFileReportsHealthAndLastErrors(t *testing.T) {
	dir := t.TempDir()
	inst, err := logging.New(logging.Options{Level: "debug", LogDir: dir})
	require.NoError(t, err)
	inst.Logger.Info("ok")
	inst.Logger.Error("boom", zap.String("event", "cli.command_failed"))
	require.NoError(t, inst.Shutdown(context.Background()))

	health, err := logging.InspectLogFile(dir)
	require.NoError(t, err)
	assert.True(t, health.Exists)
	assert.Greater(t, health.SizeBytes, int64(0))
	require.NotEmpty(t, health.LastErrors)
	assert.Contains(t, health.LastErrors[len(health.LastErrors)-1], "boom")
}

func fieldMap(entry observer.LoggedEntry) map[string]any {
	out := map[string]any{}
	for _, f := range entry.Context {
		switch f.Type {
		case zapcore.StringType:
			out[f.Key] = f.String
		case zapcore.Int64Type, zapcore.Int32Type, zapcore.Int16Type, zapcore.Int8Type:
			out[f.Key] = f.Integer
		default:
			if f.Interface != nil {
				out[f.Key] = f.Interface
			} else {
				out[f.Key] = f.String
			}
		}
	}
	return out
}
