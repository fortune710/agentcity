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

func TestDefaultPathUsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := DefaultPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".config", "agentcity", "config.yaml"), path)
}

func TestLoadInvalidYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(":\n  - bad"), 0o600))
	_, err := Load(path)
	require.Error(t, err)
}

func TestLoadDirectoryPathErrors(t *testing.T) {
	_, err := Load(t.TempDir())
	require.Error(t, err)
}

func TestLoadFillsZeroValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("port: 0\nhost: \"\"\n"), 0o600))
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 4747, cfg.Port)
	assert.Equal(t, "127.0.0.1", cfg.Host)
	assert.NotEmpty(t, cfg.SkipPersonalRoots)
	assert.Equal(t, DefaultPostHogHost, cfg.Telemetry.Host)
}

func TestHostEnvOverride(t *testing.T) {
	t.Setenv("AGENTCITY_HOST", "0.0.0.0")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0", cfg.Host)
}

func TestSaveCreatesParentAndDefaultHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "config.yaml")
	cfg := Default()
	cfg.Telemetry.Host = ""
	require.NoError(t, Save(path, cfg))
	loaded, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, DefaultPostHogHost, loaded.Telemetry.Host)
}

func TestSaveRejectsFileAsDirectory(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "notadir")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	err := Save(filepath.Join(blocker, "config.yaml"), Default())
	require.Error(t, err)
}

func TestLoadVisualPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("visual:\n  weather: fog\n  timeOfDay: night\n  reducedEffects: off\n"), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, VisualConfig{Weather: "fog", TimeOfDay: "night", ReducedEffects: "off"}, cfg.Visual)

	require.NoError(t, Save(path, cfg))
	again, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, cfg.Visual, again.Visual)
}
