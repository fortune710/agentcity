package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfig(t *testing.T) {
	cfg := Default()
	assert.Equal(t, 4747, cfg.Port)
	assert.Contains(t, cfg.SkipPersonalRoots, "Documents")
	assert.Contains(t, cfg.SkipPersonalRoots, "Downloads")
	assert.Contains(t, cfg.SkipPersonalRoots, "Desktop")
	assert.Contains(t, cfg.SkipPersonalRoots, "Library")
}

func TestLoadFromYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "port: 5050\nscanRoots:\n  - /tmp/projects\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 5050, cfg.Port)
	assert.Equal(t, []string{"/tmp/projects"}, cfg.ScanRoots)
}

func TestEnvOverridePrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("port: 5050\n"), 0o600))

	t.Setenv("AGENTCITY_PORT", "6060")
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 6060, cfg.Port)
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.NoError(t, err)
	assert.Equal(t, 4747, cfg.Port)
}
