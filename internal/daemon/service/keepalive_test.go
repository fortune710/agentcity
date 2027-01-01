package service

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	childMode = flag.String("child", "", "run as the child of KeepAlive")
	childRuns = flag.String("child-runs", "", "file that counts the child's runs")
)

// TestKeepAliveChild is the program KeepAlive runs in the tests below.
func TestKeepAliveChild(t *testing.T) {
	if *childMode == "" {
		t.Skip("only run as a child process")
	}
	f, err := os.OpenFile(*childRuns, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString("run\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	if *childMode == "hang" {
		time.Sleep(time.Minute)
	}
	data, err := os.ReadFile(*childRuns)
	require.NoError(t, err)
	if strings.Count(string(data), "run") < 3 {
		os.Exit(3) // crash twice, then exit cleanly
	}
}

func child(mode, runs string) func() *exec.Cmd {
	return func() *exec.Cmd {
		return exec.Command(os.Args[0], "-test.run=^TestKeepAliveChild$", "-child="+mode, "-child-runs="+runs) // #nosec G204 -- the test binary
	}
}

func countRuns(runs string) int {
	data, err := os.ReadFile(runs)
	if err != nil {
		return 0
	}
	return strings.Count(string(data), "run")
}

func TestKeepAliveRestartsACrashedProgramUntilItExitsCleanly(t *testing.T) {
	runs := filepath.Join(t.TempDir(), "runs")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	require.NoError(t, KeepAlive(ctx, child("crash", runs), time.Millisecond))
	assert.Equal(t, 3, countRuns(runs))
}

func TestKeepAliveStopsTheProgramWhenAsked(t *testing.T) {
	runs := filepath.Join(t.TempDir(), "runs")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- KeepAlive(ctx, child("hang", runs), time.Millisecond) }()
	require.Eventually(t, func() bool { return countRuns(runs) == 1 }, 30*time.Second, 10*time.Millisecond)

	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the program was not stopped")
	}
}

func TestKeepAliveReportsAProgramThatCannotStart(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	err := KeepAlive(context.Background(), func() *exec.Cmd { return exec.Command(missing) }, time.Millisecond)
	require.Error(t, err)
}

// An upgrade can leave the executable locked or missing for a moment.
func TestKeepAliveKeepsTryingWhenARestartCannotStart(t *testing.T) {
	runs := filepath.Join(t.TempDir(), "runs")
	missing := filepath.Join(t.TempDir(), "missing")
	calls := 0
	program := func() *exec.Cmd {
		calls++
		if calls == 2 || calls == 3 {
			return exec.Command(missing)
		}
		return child("crash", runs)()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	require.NoError(t, KeepAlive(ctx, program, time.Millisecond))
	assert.Equal(t, 3, countRuns(runs))
	assert.Equal(t, 5, calls)
}
