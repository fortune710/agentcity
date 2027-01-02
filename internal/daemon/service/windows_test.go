package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWindowsTaskMatchesGolden(t *testing.T) {
	got, err := renderWindowsTask(Spec{
		Executable: `C:\Users\Jane Doe\agentcity.exe`,
		Args:       []string{"daemon", "run", "--home", `C:\Users\Jane Doe\.agentcity`},
	}, `PC\jane & co`)
	require.NoError(t, err)
	assertGolden(t, "windows-task.xml.golden", got)
}

func TestWindowsArgQuoting(t *testing.T) {
	tests := map[string]string{
		`run`:          `run`,
		``:             `""`,
		`a b`:          `"a b"`,
		`say "hi"`:     `"say \"hi\""`,
		`C:\dir name\`: `"C:\dir name\\"`,
		`C:\dir\file`:  `C:\dir\file`,
	}
	for in, want := range tests {
		assert.Equal(t, want, windowsArg(in), "input %q", in)
	}
}

func windowsManager(t *testing.T, tool *fakeTool) Manager {
	t.Helper()
	m, err := New(Options{GOOS: "windows", Home: t.TempDir(), User: `PC\jane`, Run: tool.run})
	require.NoError(t, err)
	return m
}

func TestWindowsInstallImportsUTF16AndStarts(t *testing.T) {
	var imported []byte
	tool := &fakeTool{}
	m, err := New(Options{GOOS: "windows", Home: t.TempDir(), User: `PC\jane`, Run: func(ctx context.Context, name string, args ...string) (string, error) {
		if len(args) > 4 && args[0] == "/Create" {
			data, readErr := os.ReadFile(args[4])
			require.NoError(t, readErr)
			imported = data
		}
		return tool.run(ctx, name, args...)
	}})
	require.NoError(t, err)

	require.NoError(t, m.Install(context.Background(), Spec{Executable: `C:\agentcity.exe`, Args: []string{"daemon", "run"}}))

	require.Len(t, tool.calls, 3)
	assert.True(t, strings.HasPrefix(tool.calls[0], "powershell"))
	assert.True(t, strings.HasPrefix(tool.calls[1], "schtasks /Create /TN AgentCity Daemon (PC-jane) /XML "))
	assert.True(t, strings.HasSuffix(tool.calls[1], " /F"))
	assert.Equal(t, "schtasks /Run /TN AgentCity Daemon (PC-jane)", tool.calls[2])

	require.Greater(t, len(imported), 2)
	assert.Equal(t, []byte{0xff, 0xfe}, imported[:2], "schtasks expects UTF-16LE with a BOM")
	units := make([]uint16, 0, len(imported)/2)
	for i := 2; i+1 < len(imported); i += 2 {
		units = append(units, uint16(imported[i])|uint16(imported[i+1])<<8)
	}
	assert.Contains(t, string(utf16.Decode(units)), `<Command>C:\agentcity.exe</Command>`)
}

func TestWindowsStatus(t *testing.T) {
	tests := []struct {
		output string
		want   Status
	}{
		{"", Status{State: NotInstalled}},
		{"Running\r\n", Status{State: Running, Enabled: true}},
		{"Ready\r\n", Status{State: Stopped, Enabled: true}},
		{"Disabled\r\n", Status{State: Stopped}},
	}
	for _, tc := range tests {
		tool := &fakeTool{output: map[string]string{"powershell": tc.output}}
		got, err := windowsManager(t, tool).Status(context.Background())
		require.NoError(t, err)
		tc.want.Definition = "Task Scheduler: AgentCity Daemon (PC-jane)"
		assert.Equal(t, tc.want, got, "output %q", tc.output)
	}
}

func TestWindowsStartStopUninstall(t *testing.T) {
	ctx := context.Background()
	tool := &fakeTool{output: map[string]string{"powershell": "Running"}}
	m, err := New(Options{GOOS: "windows", Home: t.TempDir(), User: `PC\jane`, Run: func(ctx context.Context, name string, args ...string) (string, error) {
		out, err := tool.run(ctx, name, args...)
		switch {
		case name == "schtasks" && args[0] == "/End":
			tool.output["powershell"] = "Ready"
		case name == "schtasks" && args[0] == "/Run":
			tool.output["powershell"] = "Running"
		}
		return out, err
	}})
	require.NoError(t, err)

	require.NoError(t, m.Start(ctx))
	require.NoError(t, m.Stop(ctx))
	require.NoError(t, m.Start(ctx))
	require.NoError(t, m.Uninstall(ctx))
	var schtasks []string
	for _, call := range tool.calls {
		if strings.HasPrefix(call, "schtasks") {
			schtasks = append(schtasks, call)
		}
	}
	assert.Equal(t, []string{
		"schtasks /Run /TN AgentCity Daemon (PC-jane)",
		"schtasks /End /TN AgentCity Daemon (PC-jane)",
		"schtasks /Run /TN AgentCity Daemon (PC-jane)",
		"schtasks /End /TN AgentCity Daemon (PC-jane)",
		"schtasks /Delete /TN AgentCity Daemon (PC-jane) /F",
	}, schtasks)
}

func TestWindowsWithoutATask(t *testing.T) {
	ctx := context.Background()
	tool := &fakeTool{}
	m := windowsManager(t, tool)

	require.ErrorIs(t, m.Start(ctx), ErrNotInstalled)
	require.NoError(t, m.Stop(ctx))
	require.NoError(t, m.Uninstall(ctx))
	for _, call := range tool.calls {
		assert.True(t, strings.HasPrefix(call, "powershell"), "unexpected %s", call)
	}
}

func TestWindowsToolFailuresAreReported(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	tool := &fakeTool{output: map[string]string{"powershell": "Running"}, fail: map[string]error{"schtasks": boom}}
	m := windowsManager(t, tool)

	require.ErrorIs(t, m.Install(ctx, Spec{Executable: "a.exe"}), boom)
	require.ErrorIs(t, m.Start(ctx), boom)
	require.ErrorIs(t, m.Stop(ctx), boom)
	require.ErrorIs(t, m.Uninstall(ctx), boom)

	tool.fail = map[string]error{"powershell": boom}
	_, err := m.Status(ctx)
	require.ErrorIs(t, err, boom)
	require.Error(t, m.Install(ctx, Spec{Executable: "a\x01.exe"}))
}

func TestWindowsReinstallRestartsARunningDaemon(t *testing.T) {
	quickPolls(t)
	var calls []string
	ending := -1 // queries that still find the task running after /End
	m, err := New(Options{GOOS: "windows", Home: t.TempDir(), User: `PC\jane`, Run: func(_ context.Context, name string, args ...string) (string, error) {
		if name == "powershell" {
			calls = append(calls, "state")
			if ending == 0 {
				return "Ready\r\n", nil
			}
			ending--
			return "Running\r\n", nil
		}
		calls = append(calls, args[0])
		if args[0] == "/End" {
			ending = 2
		}
		return "", nil
	}})
	require.NoError(t, err)

	require.NoError(t, m.Install(context.Background(), Spec{Executable: `C:\agentcity.exe`}))
	assert.Equal(t, []string{"state", "/End", "state", "state", "state", "/Create", "/Run"}, calls)
}

func TestWindowsTaskNameBelongsToOneUser(t *testing.T) {
	tool := &fakeTool{}
	m, err := New(Options{GOOS: "windows", Home: t.TempDir(), User: `PC\o'brien`, Run: tool.run})
	require.NoError(t, err)

	status, err := m.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Task Scheduler: AgentCity Daemon (PC-o'brien)", status.Definition)
	require.Len(t, tool.calls, 1)
	assert.Contains(t, tool.calls[0], `-TaskName 'AgentCity Daemon (PC-o''brien)' -TaskPath '\'`)
}

func TestWindowsStateIgnoresNoiseButNotFailures(t *testing.T) {
	tool := &fakeTool{output: map[string]string{"powershell": "WARNING: profile\r\nReady\r\n"}}
	status, err := windowsManager(t, tool).Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Stopped, status.State)
	assert.Contains(t, tool.calls[0], "-ErrorAction Stop")
	assert.Contains(t, tool.calls[0], "ObjectNotFound", "only a missing task is not an error")

	tool.output["powershell"] = "Access is denied.\r\n"
	_, err = windowsManager(t, tool).Status(context.Background())
	require.ErrorContains(t, err, "Access is denied")
}

func TestWindowsTaskRejectsEnvironmentReferences(t *testing.T) {
	// Task Scheduler would replace %TEMP% before starting the program.
	_, err := renderWindowsTask(Spec{Executable: `C:\%TEMP%\agentcity.exe`}, `PC\jane`)
	require.Error(t, err)
	_, err = renderWindowsTask(Spec{Executable: `C:\100%\agentcity.exe`}, `PC\jane`)
	require.NoError(t, err, "a single percent sign is just a name")
}
