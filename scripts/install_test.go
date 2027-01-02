package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestInstallScriptNonInteractiveDefaultsOff(t *testing.T) {
	home := t.TempDir()
	bin := writeFakeBinary(t)
	cmd := exec.Command("sh", installScript(t))
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"CI=true",
		"AGENTCITY_BIN="+bin,
		"AGENTCITY_INSTALL_DIR="+filepath.Join(home, "bin"),
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	cfg := readTelemetry(t, home)
	assert.Equal(t, false, cfg["enabled"])
	assert.Equal(t, true, cfg["prompted"])
}

func TestInstallScriptInteractiveYes(t *testing.T) {
	home := t.TempDir()
	bin := writeFakeBinary(t)
	cmd := exec.Command("sh", installScript(t))
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"CI=",
		"AGENTCITY_FORCE_PROMPT=1",
		"AGENTCITY_BIN="+bin,
		"AGENTCITY_INSTALL_DIR="+filepath.Join(home, "bin"),
	)
	cmd.Stdin = strings.NewReader("y\n")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Contains(t, strings.ToLower(string(out)), "telemetry")
	assert.Contains(t, string(out), "file contents")

	cfg := readTelemetry(t, home)
	assert.Equal(t, true, cfg["enabled"])
	assert.Equal(t, true, cfg["prompted"])
}

func TestInstallScriptInteractiveNo(t *testing.T) {
	home := t.TempDir()
	bin := writeFakeBinary(t)
	cmd := exec.Command("sh", installScript(t))
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"CI=",
		"AGENTCITY_FORCE_PROMPT=1",
		"AGENTCITY_BIN="+bin,
		"AGENTCITY_INSTALL_DIR="+filepath.Join(home, "bin"),
	)
	cmd.Stdin = strings.NewReader("n\n")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	cfg := readTelemetry(t, home)
	assert.Equal(t, false, cfg["enabled"])
	assert.Equal(t, true, cfg["prompted"])
}

// install runs the script with a stand-in binary that records how it is called.
func install(t *testing.T, binary string, env ...string) (output, calls string) {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(t.TempDir(), "agentcity")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\necho \"$*\" >>\"$HOME/calls\"\n"+binary), 0o755))
	cmd := exec.Command("sh", installScript(t))
	cmd.Env = append(os.Environ(), append([]string{
		"HOME=" + home, "CI=", "GITHUB_ACTIONS=", "SUDO_USER=", "AGENTCITY_DAEMON=",
		"AGENTCITY_BIN=" + bin, "AGENTCITY_INSTALL_DIR=" + filepath.Join(home, "bin"),
	}, env...)...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	recorded, err := os.ReadFile(filepath.Join(home, "calls"))
	if !os.IsNotExist(err) {
		require.NoError(t, err)
	}
	return string(out), string(recorded)
}

func TestInstallScriptStartsTheDaemon(t *testing.T) {
	_, calls := install(t, "")
	assert.Equal(t, "daemon enable\n", calls)
}

func TestInstallScriptLeavesTheDaemonOff(t *testing.T) {
	for _, env := range []string{"CI=true", "GITHUB_ACTIONS=true", "AGENTCITY_DAEMON=off", "AGENTCITY_DAEMON=0"} {
		_, calls := install(t, "", env)
		assert.Empty(t, calls, env)
	}
}

func TestInstallScriptDoesNotInstallTheServiceForRoot(t *testing.T) {
	// Under sudo the service would belong to root, not to the person installing.
	stubs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(stubs, "id"), []byte("#!/bin/sh\necho 0\n"), 0o755))
	out, calls := install(t, "", "SUDO_USER=ada", "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
	assert.Empty(t, calls)
	assert.Contains(t, out, "agentcity daemon enable")
}

func TestInstallScriptSucceedsWhenTheDaemonCannotStart(t *testing.T) {
	out, calls := install(t, "exit 1\n")
	assert.Equal(t, "daemon enable\n", calls)
	assert.Contains(t, out, "agentcity daemon enable")
	assert.Contains(t, out, "installed agentcity")
}

func installScript(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(file), "install.sh")
}

func writeFakeBinary(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agentcity")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\necho agentcity\n"), 0o755))
	return path
}

func readTelemetry(t *testing.T, home string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, ".config", "agentcity", "config.yaml"))
	require.NoError(t, err)
	var doc struct {
		Telemetry map[string]any `yaml:"telemetry"`
	}
	require.NoError(t, yaml.Unmarshal(data, &doc))
	require.NotNil(t, doc.Telemetry)
	return doc.Telemetry
}
