package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInitHooksInstallsDetectedAgent(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	var out bytes.Buffer
	cmd := newInitCmd(&out)
	cmd.SetArgs([]string{root, "--hooks"})
	require.NoError(t, cmd.Execute())
	config, err := os.ReadFile(filepath.Join(root, ".cursor", "hooks.json"))
	require.NoError(t, err)
	require.Contains(t, string(config), "agentcity hook cursor")
}

func TestInitHooksDoesNotCreateCityWhenConfigIsInvalid(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".cursor", "hooks.json"), []byte(`{"hooks":false}`), 0o600))
	var out bytes.Buffer
	cmd := newInitCmd(&out)
	cmd.SetArgs([]string{root, "--hooks"})
	require.Error(t, cmd.Execute())
	_, err := os.Stat(filepath.Join(root, ".agentcity", "city.json"))
	require.True(t, os.IsNotExist(err))
}
