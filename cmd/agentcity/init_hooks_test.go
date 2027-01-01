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

func TestInitHooksCanBeRetriedWithoutOverwritingCity(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	var first bytes.Buffer
	cmd := newInitCmd(&first)
	cmd.SetArgs([]string{root, "--name", "Original"})
	require.NoError(t, cmd.Execute())
	cityPath := filepath.Join(root, ".agentcity", "city.json")
	original, err := os.ReadFile(cityPath)
	require.NoError(t, err)
	var second bytes.Buffer
	cmd = newInitCmd(&second)
	cmd.SetArgs([]string{root, "--hooks"})
	require.NoError(t, cmd.Execute())
	got, err := os.ReadFile(cityPath)
	require.NoError(t, err)
	require.Equal(t, original, got)
	require.Contains(t, second.String(), "Installed hooks")
	_, err = os.Stat(filepath.Join(root, ".cursor", "hooks.json"))
	require.NoError(t, err)
}

func TestInitHooksRejectsInvalidExistingCity(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(root, ".agentcity"), 0o755))
	cityPath := filepath.Join(root, ".agentcity", "city.json")
	require.NoError(t, os.WriteFile(cityPath, []byte(`not-json`), 0o600))
	var output bytes.Buffer
	cmd := newInitCmd(&output)
	cmd.SetArgs([]string{root, "--hooks"})
	require.Error(t, cmd.Execute())
	got, err := os.ReadFile(cityPath)
	require.NoError(t, err)
	require.Equal(t, "not-json", string(got))
	_, err = os.Stat(filepath.Join(root, ".cursor", "hooks.json"))
	require.True(t, os.IsNotExist(err))
}
