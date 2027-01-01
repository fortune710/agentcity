package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemdDefinitionMatchesGolden(t *testing.T) {
	got, err := renderSystemd(goldenSpec())
	require.NoError(t, err)
	assertGolden(t, "systemd.service.golden", got)
}

func TestSystemdProgramAndArgumentEscaping(t *testing.T) {
	// systemd expands $ in arguments but not in the program name.
	got, err := renderSystemd(Spec{Executable: "/opt/100%/$HOME/agentcity", Args: []string{"$x"}})
	require.NoError(t, err)
	assert.Contains(t, string(got), `ExecStart="/opt/100%%/$HOME/agentcity" "$$x"`)

	// It refuses quotes and backslashes there, so env runs such a path.
	got, err = renderSystemd(Spec{Executable: `/opt/o'brien/$x/"q"\agentcity`})
	require.NoError(t, err)
	assert.Contains(t, string(got), `ExecStart="/usr/bin/env" "/opt/o'brien/$$x/\"q\"\\agentcity"`)

	_, err = renderSystemd(Spec{Executable: "/opt/o'brien=x/agentcity"})
	require.Error(t, err, "env would read that as a variable")
}

func TestSystemdAcceptsTheUnitsWeRender(t *testing.T) {
	analyze, err := exec.LookPath("systemd-analyze")
	if err != nil || runtime.GOOS != "linux" {
		t.Skip("needs systemd-analyze")
	}
	for _, name := range []string{"plain", "a b", "$x", "100%", "o'brien", `say "hi"`, `back\slash`} {
		dir := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.MkdirAll(dir, 0o750))
		program := filepath.Join(dir, "agentcity")
		require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\n"), 0o700)) // #nosec G306 -- test program
		data, err := renderSystemd(Spec{Executable: program, Args: []string{"daemon", "run"}, SearchPath: dir})
		require.NoError(t, err)
		unit := filepath.Join(t.TempDir(), "agentcity.service")
		require.NoError(t, os.WriteFile(unit, data, 0o600))

		cmd := exec.Command(analyze, "--user", "verify", unit) // #nosec G204 -- test
		cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+t.TempDir())
		out, err := cmd.CombinedOutput()
		assert.NoError(t, err, "%q: %s", name, out)
	}
}

func TestSystemdUsesTheUserManagersConfigHome(t *testing.T) {
	ctx := context.Background()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "only-this-shell"))
	for _, quoted := range []bool{false, true} {
		config := filepath.Join(t.TempDir(), "manager config")
		value := config
		if quoted {
			value = "$'" + strings.ReplaceAll(config, `\`, `\\`) + "'"
		}
		tool := &fakeTool{output: map[string]string{
			"systemctl --user show-environment": "PATH=/usr/bin\nXDG_CONFIG_HOME=" + value + "\n",
			"systemctl --user is-active":        "inactive\n",
			"systemctl --user is-enabled":       "enabled\n",
		}}
		m, home := manager(t, "linux", tool)
		require.NoError(t, m.Install(ctx, goldenSpec2(home)))

		unit := filepath.Join(config, "systemd", "user", "agentcity.service")
		assert.FileExists(t, unit)
		status, err := m.Status(ctx)
		require.NoError(t, err)
		assert.Equal(t, unit, status.Definition)
		require.NoError(t, m.Uninstall(ctx))
		assert.NoFileExists(t, unit)
	}
}

func TestSystemdStopsADaemonWhoseUnitFileWasDeleted(t *testing.T) {
	tool := &fakeTool{output: map[string]string{"systemctl --user is-active": "active\n"}}
	m, _ := manager(t, "linux", tool)
	require.NoError(t, m.Stop(context.Background()))
	require.NoError(t, m.Uninstall(context.Background()))
	stops := 0
	for _, call := range tool.calls {
		if call == "systemctl --user stop agentcity.service" {
			stops++
		}
	}
	assert.Equal(t, 2, stops, "%v", tool.calls)
}

func TestSystemdStatusReportsABrokenBus(t *testing.T) {
	boom := errors.New("exit status 1")
	tool := &fakeTool{
		output: map[string]string{"systemctl --user is-active": "Failed to connect to bus: No such file or directory\n"},
		fail:   map[string]error{"systemctl --user is-active": boom},
	}
	m, home := manager(t, "linux", tool)
	require.NoError(t, m.Install(context.Background(), goldenSpec2(home)))

	_, err := m.Status(context.Background())
	require.ErrorIs(t, err, boom)
}

func TestSystemdLifecycle(t *testing.T) {
	ctx := context.Background()
	tool := &fakeTool{output: map[string]string{
		"systemctl --user is-active":  "active\n",
		"systemctl --user is-enabled": "enabled\n",
	}}
	m, home := manager(t, "linux", tool)
	unit := filepath.Join(home, ".config", "systemd", "user", "agentcity.service")

	require.ErrorIs(t, m.Start(ctx), ErrNotInstalled)
	require.NoError(t, m.Stop(ctx))
	tool.calls = nil
	require.NoError(t, m.Install(ctx, goldenSpec2(home)))
	assert.FileExists(t, unit)
	assert.Equal(t, []string{
		"systemctl --user show-environment",
		"systemctl --user daemon-reload",
		"systemctl --user enable agentcity.service",
		"systemctl --user restart agentcity.service",
	}, tool.calls)

	status, err := m.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, Status{State: Running, Enabled: true, Definition: unit}, status)

	tool.calls = nil
	require.NoError(t, m.Start(ctx))
	require.NoError(t, m.Stop(ctx))
	require.NoError(t, m.Uninstall(ctx))
	assert.NoFileExists(t, unit)
	assert.Equal(t, []string{
		"systemctl --user show-environment",
		"systemctl --user start agentcity.service",
		"systemctl --user show-environment",
		"systemctl --user stop agentcity.service",
		"systemctl --user show-environment",
		"systemctl --user disable --now agentcity.service",
		"systemctl --user daemon-reload",
	}, tool.calls)
}

func goldenSpec2(home string) Spec {
	spec := goldenSpec()
	spec.LogDir = filepath.Join(home, "logs")
	return spec
}

func TestSystemdWithoutAUserSessionIsUnsupported(t *testing.T) {
	tool := &fakeTool{fail: map[string]error{"systemctl --user show-environment": errors.New("no bus")}}
	m, home := manager(t, "linux", tool)

	err := m.Install(context.Background(), goldenSpec2(home))
	require.ErrorIs(t, err, ErrUnsupported)
	assert.NoFileExists(t, filepath.Join(home, ".config", "systemd", "user", "agentcity.service"))
}

func TestToolFailureIsReported(t *testing.T) {
	boom := errors.New("boom")
	tool := &fakeTool{fail: map[string]error{"systemctl --user enable": boom}}
	m, home := manager(t, "linux", tool)
	require.ErrorIs(t, m.Install(context.Background(), goldenSpec2(home)), boom)
}

func TestSystemdDefinitionRejectsLineBreaks(t *testing.T) {
	_, err := renderSystemd(Spec{Executable: "/bin/agentcity\nExecStartPre=/bin/evil"})
	require.Error(t, err)
}
