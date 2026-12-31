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
