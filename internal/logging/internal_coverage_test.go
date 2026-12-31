package logging

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type stubStringer struct{ v string }

func (s stubStringer) String() string { return s.v }

func TestShutdownDefaultAndReset(t *testing.T) {
	ResetDefaultForTest()
	t.Cleanup(ResetDefaultForTest)
	require.NoError(t, ShutdownDefault(context.Background()))

	inst, err := Init(Options{LogDir: t.TempDir(), CLIVersion: "dev"})
	require.NoError(t, err)
	require.NotNil(t, inst)
	require.NoError(t, ShutdownDefault(context.Background()))
}

func TestPostHogLogsURLBranches(t *testing.T) {
	got, err := postHogLogsURL("")
	require.NoError(t, err)
	assert.Equal(t, defaultPostHogHost+postHogLogsPath, got)

	got, err = postHogLogsURL("us.i.posthog.com")
	require.NoError(t, err)
	assert.Equal(t, "https://us.i.posthog.com"+postHogLogsPath, got)

	_, err = postHogLogsURL("https://")
	require.Error(t, err)

	_, err = postHogLogsURL("ftp://us.i.posthog.com")
	require.Error(t, err)

	_, err = postHogLogsURL("://bad")
	require.Error(t, err)
}

func TestRedactFieldAndAnyBranches(t *testing.T) {
	fields := RedactFields([]zap.Field{
		zap.Binary("bin", []byte("phc"+"_bin")),
		zap.Stringer("stringer", stubStringer{v: "gho" + "_str"}),
		{Key: "bad-bytes", Type: zapcore.ByteStringType, Interface: "nope"},
		{Key: "nil-error", Type: zapcore.ErrorType},
		{Key: "nil-stringer", Type: zapcore.StringerType},
		zap.Int("count", 3),
		zap.Any("mixed", map[string]any{
			"empty":  nil,
			"blob":   []byte("ghp" + "_blob"),
			"err":    fmt.Errorf("phx" + "_err"),
			"label":  stubStringer{v: "session_token=abc"},
			"plain":  7,
			"source": "drop-me",
		}),
	})
	got := map[string]zap.Field{}
	for _, f := range fields {
		got[f.Key] = f
	}
	assert.NotContains(t, string(got["bin"].Interface.([]byte)), "phc"+"_bin")
	assert.Contains(t, got["stringer"].String, "[REDACTED]")
	assert.Equal(t, "nope", got["bad-bytes"].Interface)
	assert.Equal(t, int64(3), got["count"].Integer)
	payload := got["mixed"].Interface.(map[string]any)
	_, hasSource := payload["source"]
	assert.False(t, hasSource)
	assert.Equal(t, 7, payload["plain"])
}

func TestLogRecordLevelRejectsInvalidJSON(t *testing.T) {
	assert.Equal(t, "", logRecordLevel("not-json"))
	assert.Equal(t, "error", logRecordLevel(`{"level":"ERROR"}`))
}
