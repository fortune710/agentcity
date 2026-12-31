package scanner

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestScanLogsCompletedEvent(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	root := t.TempDir()
	writeTree(t, root)
	files, err := Scan(root)
	require.NoError(t, err)
	require.NotEmpty(t, files)

	require.NotEmpty(t, logs.FilterMessage("scanner.completed").All())
	entry := logs.FilterMessage("scanner.completed").All()[0]
	got := map[string]any{}
	for _, f := range entry.Context {
		got[f.Key] = f.Integer
		if f.String != "" {
			got[f.Key] = f.String
		}
	}
	assert.Equal(t, "scanner.completed", got["event"])
	_, hasDuration := got["duration_ms"]
	assert.True(t, hasDuration)
}
