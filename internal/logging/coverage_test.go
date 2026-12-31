package logging_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestInitInstallsDefaultLogger(t *testing.T) {
	prev := logging.L()
	t.Cleanup(func() { logging.SetDefault(prev) })

	inst, err := logging.Init(logging.Options{Level: "debug", LogDir: t.TempDir(), CLIVersion: "dev"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inst.Shutdown(context.Background()) })
	assert.True(t, logging.HasDefault())
	logging.L().Info("init-ok")
}

func TestInitReturnsErrorOnBadToken(t *testing.T) {
	_, err := logging.Init(logging.Options{
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  "not-a-project-token",
	})
	require.Error(t, err)
}

func TestNewIgnoresInvalidTokenWhenShippingDisabled(t *testing.T) {
	inst, err := logging.New(logging.Options{
		LogDir:        t.TempDir(),
		ShipToPostHog: false,
		PostHogToken:  "phx" + "_personal_should_ignore",
	})
	require.NoError(t, err)
	require.NoError(t, inst.Shutdown(context.Background()))
}

func TestNewUsesDefaultLogDirAndRejectsFileAsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	inst, err := logging.New(logging.Options{Level: "warn", CLIVersion: ""})
	require.NoError(t, err)
	inst.Logger.Warn("default-dir")
	require.NoError(t, inst.Shutdown(context.Background()))
	_, err = os.Stat(filepath.Join(home, ".config", "agentcity", "logs", "agentcity.log"))
	require.NoError(t, err)

	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	_, err = logging.New(logging.Options{LogDir: blocker})
	require.Error(t, err)
}

func TestSamplingThereafterDefaultAndDebugLevel(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	inst, err := logging.New(logging.Options{
		Level:           "debug",
		LogDir:          t.TempDir(),
		ExtraCore:       core,
		SamplingInitial: 1,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inst.Shutdown(context.Background()) })
	inst.Logger.Debug("once")
	inst.Logger.Error("err-level")
	assert.GreaterOrEqual(t, logs.Len(), 1)
}

func TestInspectMissingLogAndDefaultDir(t *testing.T) {
	health, err := logging.InspectLogFile(t.TempDir())
	require.NoError(t, err)
	assert.False(t, health.Exists)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	health, err = logging.InspectLogFile("")
	require.NoError(t, err)
	assert.False(t, health.Exists)
}

func TestInspectIgnoresInfoLinesAndReadsLargeRecords(t *testing.T) {
	dir := t.TempDir()
	large := `{"level":"info","msg":"` + strings.Repeat("x", 70*1024) + `"}` + "\n"
	body := large + `{"level":"info","msg":"no errors"}` + "\n" + `{"level":"error","msg":"later failure"}` + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "agentcity.log"), []byte(body), 0o600))
	health, err := logging.InspectLogFile(dir)
	require.NoError(t, err)
	require.Len(t, health.LastErrors, 1)
	assert.Contains(t, health.LastErrors[0], "later failure")
}

func TestInspectKeepsLastFiveErrors(t *testing.T) {
	dir := t.TempDir()
	var body string
	for i := 0; i < 7; i++ {
		body += `{"level":"error","msg":"e"}` + "\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "agentcity.log"), []byte(body), 0o600))
	health, err := logging.InspectLogFile(dir)
	require.NoError(t, err)
	assert.Len(t, health.LastErrors, 5)
}

func TestShutdownNilAndSetDefaultNil(t *testing.T) {
	var inst *logging.Instance
	require.NoError(t, inst.Shutdown(context.Background()))
	prev := logging.L()
	logging.SetDefault(nil)
	assert.NotNil(t, logging.L())
	logging.SetDefault(prev)
}

func TestContextNilAndEmptyRedact(t *testing.T) {
	assert.Equal(t, "", logging.RedactString(""))
	assert.Nil(t, logging.RedactFields(nil))
	ctx := logging.IntoContext(context.TODO(), zap.NewNop())
	require.NotNil(t, ctx)
	_ = logging.FromContext(context.TODO())
}

func TestOTLPRejectsNonProjectTokenAndBadHost(t *testing.T) {
	_, err := logging.New(logging.Options{
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  "abc123",
	})
	require.Error(t, err)

	_, err = logging.New(logging.Options{
		LogDir:        t.TempDir(),
		ShipToPostHog: true,
		PostHogToken:  "phc" + "_ok",
		PostHogHost:   "://bad",
	})
	require.Error(t, err)
}

func TestLevelCoreDropsDisabledEntries(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	inst, err := logging.New(logging.Options{
		Level:     "error",
		LogDir:    t.TempDir(),
		ExtraCore: core,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = inst.Shutdown(context.Background()) })
	inst.Logger.Info("nope")
	inst.Logger.Error("yes")
	assert.Equal(t, 1, logs.Len())
}
