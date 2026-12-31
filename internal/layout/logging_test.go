package layout

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestPackLogsLayoutBuilt(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	_, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.25})
	require.NoError(t, err)
	require.NotEmpty(t, logs.FilterMessage("layout.built").All())
}

func TestReplanLogsLayoutReplanned(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	base, err := Pack(nil, sampleFiles(), PackOptions{SpareRatio: 0.25})
	require.NoError(t, err)
	_, err = Replan(base, ReplanOptions{Compact: true})
	require.NoError(t, err)
	require.NotEmpty(t, logs.FilterMessage("layout.replanned").All())
}
