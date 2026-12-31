package tests

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestIngestReportsLogsEvent(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	root := t.TempDir()
	writeCity(t, root, `{
	  "version": 1,
	  "name": "demo",
	  "grid": {"unit": 1, "roadWidth": 2},
	  "districts": [],
	  "buildings": [
	    {"id": "b_packer", "path": "internal/layout/packer.ts", "districtId": "dst_x", "pos": {"x": 0, "z": 0}, "footprint": {"w": 1, "d": 1}, "lotStatus": "occupied"}
	  ]
	}`)
	reportDir := filepath.Join(root, ".agentcity", "reports")
	require.NoError(t, os.MkdirAll(reportDir, 0o755))
	src, err := os.ReadFile(filepath.Join("testdata", "vitest_fail.json"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(reportDir, "vitest.json"), src, 0o644))

	_, _, err = IngestReports(root, reportDir, time.Now().UTC(), nil)
	require.NoError(t, err)
	require.NotEmpty(t, logs.FilterMessage("tests.report_ingested").All())
}
