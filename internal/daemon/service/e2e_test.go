package service

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var keeperNumber = flag.String("keeper", "", "run as the Windows keeper of a ping")

// TestKeeperHelper is what the Windows task runs: KeepAlive around a stand-in.
func TestKeeperHelper(t *testing.T) {
	if *keeperNumber == "" {
		t.Skip("only run by the scheduled task")
	}
	require.NoError(t, KeepAlive(context.Background(), func() *exec.Cmd {
		return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE"), "-n", *keeperNumber, "127.0.0.1") // #nosec G204 -- test
	}, time.Second))
}

// sleeper is a stand-in daemon. Its number identifies the processes it starts.
// On unix it takes five seconds to exit, as a daemon with work to finish would.
// On Windows it runs under KeepAlive, as the daemon does there.
func sleeper(number string) Spec {
	if runtime.GOOS == "windows" {
		return Spec{
			Executable: os.Args[0],
			Args:       []string{"-test.run=^TestKeeperHelper$", "-test.timeout=0", "-keeper=" + number},
		}
	}
	return Spec{
		Executable: "/bin/sh",
		Args:       []string{"-c", "trap 'sleep 5; exit 0' TERM; sleep " + number + " & wait"},
		SearchPath: "/usr/bin:/bin",
	}
}

// The runner's own /tmp/provjobd502632181 holds "3218". Taking it for ours
// killed the runner.
func TestOnlyTheSleepersOwnProcessesAreMatched(t *testing.T) {
	assert.True(t, startedBySleeper("4288 sleep 3218", "3218"))
	assert.True(t, startedBySleeper("4287 /bin/sh -c trap 'sleep 5; exit 0' TERM; sleep 3218 & wait", "3218"))
	assert.True(t, startedBySleeper(`120 "C:\Windows\System32\PING.EXE" -n 3218 127.0.0.1`, "3218"))
	assert.False(t, startedBySleeper("1936 /tmp/provjobd502632181", "3218"))
	assert.False(t, startedBySleeper("3218 /usr/bin/other", "3218"))
	assert.False(t, startedBySleeper("9 sleep 32180", "3218"))
}

// startedBySleeper reports whether a process line is one that sleeper(number)
// starts. The test kills what this matches, so the digits alone are not enough.
func startedBySleeper(line, number string) bool {
	return regexp.MustCompile(`(?:sleep|-n) ` + number + `(?:\s|$)`).MatchString(line)
}

// processes lists "pid command" of the running processes of sleeper(number).
func processes(t *testing.T, number string) []string {
	t.Helper()
	cmd := exec.Command("ps", "-ax", "-o", "pid=,command=")
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
			`Get-CimInstance Win32_Process -Filter "Name='PING.EXE'" | ForEach-Object { "$($_.ProcessId) $($_.CommandLine)" }`)
	}
	out, err := cmd.Output()
	require.NoError(t, err)
	var found []string
	for _, line := range strings.Split(string(out), "\n") {
		if startedBySleeper(strings.TrimSpace(line), number) {
			found = append(found, strings.TrimSpace(line))
		}
	}
	return found
}

func kill(t *testing.T, line string) {
	t.Helper()
	pid, err := strconv.Atoi(strings.Fields(line)[0])
	require.NoError(t, err)
	if process, err := os.FindProcess(pid); err == nil {
		_ = process.Kill() // it may have gone with its parent
	}
}

// TestRealServiceManager registers a real service that only sleeps. It changes
// the machine's service manager, so it runs only when asked to (in CI).
func TestRealServiceManager(t *testing.T) {
	if os.Getenv("AGENTCITY_SERVICE_E2E") != "1" {
		t.Skip("set AGENTCITY_SERVICE_E2E=1 on a throwaway machine to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	opts := Options{}
	if runtime.GOOS == "darwin" {
		opts.Home = t.TempDir() // launchctl loads a plist from any folder
	}
	m, err := New(opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Uninstall(context.Background()) })
	logDir := t.TempDir()
	install := func(number string) {
		t.Helper()
		spec := sleeper(number)
		spec.LogDir = logDir
		require.NoError(t, m.Install(ctx, spec))
	}
	waitFor := func(step string, want State, number string) {
		t.Helper()
		var status Status
		var running []string
		ok := assert.Eventually(t, func() bool {
			status, err = m.Status(ctx)
			running = processes(t, number)
			return err == nil && status.State == want && (len(running) > 0) == (want == Running)
		}, 3*time.Minute, time.Second)
		t.Logf("%-22s state=%q enabled=%t processes=%q error=%v", step, status.State, status.Enabled, running, err)
		require.True(t, ok, "%s: never became %s", step, want)
	}

	install("3217")
	waitFor("installed", Running, "3217")

	install("3218")
	waitFor("reinstalled", Running, "3218")
	assert.Empty(t, processes(t, "3217"), "the old program was stopped")

	before := processes(t, "3218")
	for _, line := range before {
		kill(t, line)
	}
	assert.Eventually(t, func() bool {
		now := processes(t, "3218")
		return len(now) > 0 && now[0] != before[0]
	}, 3*time.Minute, time.Second, "a crashed daemon was not restarted")
	waitFor("restarted after kill", Running, "3218")

	require.NoError(t, m.Stop(ctx))
	waitFor("stopped", Stopped, "3218")
	require.NoError(t, m.Start(ctx))
	waitFor("started", Running, "3218")
	require.NoError(t, m.Uninstall(ctx))
	status, err := m.Status(ctx)
	require.NoError(t, err)
	t.Logf("%-22s state=%q", "uninstalled", status.State)
	assert.Equal(t, NotInstalled, status.State)
	assert.Empty(t, processes(t, "3218"))
}
