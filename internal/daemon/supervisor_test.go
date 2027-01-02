package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/protocol"
)

const (
	eventually = 15 * time.Second
	tick       = 20 * time.Millisecond
)

type daemonRun struct {
	reg    *Registry
	url    string
	logs   *observer.ObservedLogs
	cancel context.CancelFunc
	done   chan error
}

func (d *daemonRun) stop(t *testing.T) {
	t.Helper()
	d.cancel()
	select {
	case err := <-d.done:
		require.NoError(t, err)
		d.done <- nil // stop can be called again
	case <-time.After(eventually):
		t.Fatal("the daemon did not stop")
	}
}

// startDaemon runs a supervisor over reg that discovers only under home.
func startDaemon(t *testing.T, reg *Registry, home string) *daemonRun {
	t.Helper()
	return startDaemonRescanning(t, reg, home, 100*time.Millisecond)
}

func startDaemonRescanning(t *testing.T, reg *Registry, home string, rescan time.Duration) *daemonRun {
	t.Helper()
	return startDaemonWith(t, reg, SupervisorOptions{Rescan: rescan, Discovery: DiscoveryOptions{Home: home}})
}

func startDaemonWith(t *testing.T, reg *Registry, opts SupervisorOptions) *daemonRun {
	t.Helper()
	opts.Registry, opts.Poll = reg, 50*time.Millisecond
	if opts.Discovery.Home == "" {
		opts.Discovery.Home = t.TempDir()
	}
	core, logs := observer.New(zap.DebugLevel)
	ctx, cancel := context.WithCancel(logging.IntoContext(context.Background(), zap.New(core)))
	d := &daemonRun{reg: reg, logs: logs, cancel: cancel, done: make(chan error, 1)}
	go func() {
		d.done <- Run(ctx, opts)
	}()
	t.Cleanup(func() { d.stop(t) })
	require.Eventually(t, func() bool {
		state, running, err := Running(reg.dir)
		d.url = state.URL
		return err == nil && running && state.URL != "" && state.PID == os.Getpid()
	}, eventually, tick)
	return d
}

func (d *daemonRun) served(t *testing.T) map[string]string {
	t.Helper()
	res, err := http.Get(d.url + "/api/cities") // #nosec G107 -- local test server
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	var list []struct{ ID, Name string }
	require.NoError(t, json.Unmarshal(body, &list))
	out := map[string]string{}
	for _, c := range list {
		out[c.Name] = c.ID
	}
	return out
}

func (d *daemonRun) serves(t *testing.T, names ...string) {
	t.Helper()
	assert.Eventually(t, func() bool {
		got := d.served(t)
		for _, name := range names {
			if got[name] == "" {
				return false
			}
		}
		return len(got) == len(names)
	}, eventually, tick, "serves %v, have %v", names, d.served(t))
}

func project(t *testing.T, parent, name string) string {
	t.Helper()
	dir := newCityDir(t, parent, name, "")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600))
	return dir
}

func buildingPaths(t *testing.T, root string) []string {
	t.Helper()
	c, err := citybuild.Load(root)
	require.NoError(t, err)
	var out []string
	for _, b := range c.Buildings {
		if b.Path != nil {
			out = append(out, *b.Path)
		}
	}
	return out
}

func TestSupervisorServesAndUpdatesEveryCity(t *testing.T) {
	reg := Open(t.TempDir())
	work := t.TempDir()
	alpha, beta := project(t, work, "alpha"), project(t, work, "beta")
	for _, c := range []string{alpha, beta} {
		_, err := reg.Register(c, "", SourceInit)
		require.NoError(t, err)
	}
	d := startDaemon(t, reg, t.TempDir())
	d.serves(t, "alpha", "beta")
	assert.Equal(t, []string{"main.go"}, buildingPaths(t, beta))

	ctx, cancel := context.WithTimeout(context.Background(), eventually)
	defer cancel()
	conn, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(d.url, "http")+"/ws?city="+d.served(t)["alpha"], nil)
	require.NoError(t, err)
	if res.Body != nil {
		defer func() { _ = res.Body.Close() }()
	}
	defer func() { _ = conn.CloseNow() }()
	next := func() protocol.Envelope {
		t.Helper()
		_, data, err := conn.Read(ctx)
		require.NoError(t, err)
		var env protocol.Envelope
		require.NoError(t, json.Unmarshal(data, &env))
		return env
	}
	require.Equal(t, protocol.TypeCitySnapshot, next().Type)

	require.NoError(t, os.WriteFile(filepath.Join(alpha, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))
	for {
		env := next()
		if env.Type != protocol.TypeBuildingUpdated {
			continue
		}
		var update protocol.BuildingUpdated
		require.NoError(t, json.Unmarshal(env.Payload, &update))
		assert.Equal(t, 2, update.NewLoc)
		break
	}

	require.NoError(t, os.WriteFile(filepath.Join(beta, "cart.go"), []byte("package main\n"), 0o600))
	assert.Eventually(t, func() bool { return len(buildingPaths(t, beta)) == 2 }, eventually, tick)

	d.stop(t)
	_, running, err := Running(reg.dir)
	require.NoError(t, err)
	assert.False(t, running)
	assert.NoFileExists(t, filepath.Join(reg.dir, stateFile))
	for _, event := range []string{"daemon.started", "daemon.city_registered", "daemon.stopped"} {
		assert.NotEmpty(t, d.logs.FilterMessage(event).All(), event)
	}
}

func TestSupervisorFollowsTheRegistry(t *testing.T) {
	reg := Open(t.TempDir())
	d := startDaemon(t, reg, t.TempDir())
	d.serves(t)

	city := project(t, t.TempDir(), "gamma")
	_, err := reg.Register(city, "cty_gamma", SourceInit)
	require.NoError(t, err)
	d.serves(t, "gamma")

	_, err = reg.Untrack(city)
	require.NoError(t, err)
	d.serves(t)
	assert.NotEmpty(t, d.logs.FilterMessage("daemon.city_untracked").All())
}

func TestSupervisorDiscoversCities(t *testing.T) {
	home := resolvedTempDir(t)
	city := project(t, filepath.Join(home, "code"), "found")
	reg := Open(t.TempDir())
	d := startDaemon(t, reg, home)
	d.serves(t, "found")

	list, err := reg.List()
	require.NoError(t, err)
	require.Equal(t, []string{city}, paths(list))
	assert.Equal(t, SourceDiscovery, list[0].Source)

	later := project(t, filepath.Join(home, "code"), "later")
	d.serves(t, "found", "later")
	// A deleted project is forgotten at the next rescan.
	require.NoError(t, os.RemoveAll(later))
	d.serves(t, "found")
	d.stop(t)
	assert.Len(t, d.logs.FilterMessage("daemon.city_untracked").All(), 1, "each city is reported once")
}

func TestSupervisorNeverCreatesACity(t *testing.T) {
	reg := Open(t.TempDir())
	city := project(t, t.TempDir(), "branchy")
	_, err := reg.Register(city, "", SourceInit)
	require.NoError(t, err)
	// A branch without city.json is checked out before the daemon starts.
	saved, err := os.ReadFile(filepath.Join(city, ".agentcity", "city.json"))
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(city, ".agentcity", "city.json")))

	d := startDaemon(t, reg, t.TempDir())
	require.Eventually(t, func() bool { return d.logs.FilterMessage("daemon.watch_error").Len() > 0 }, eventually, tick)
	d.serves(t)
	assert.NoFileExists(t, filepath.Join(city, ".agentcity", "city.json"))

	require.NoError(t, os.WriteFile(filepath.Join(city, ".agentcity", "city.json"), saved, 0o600))
	d.serves(t, "branchy")
}

func TestSupervisorLeavesAnUnchangedCityFileAlone(t *testing.T) {
	reg := Open(t.TempDir())
	city := project(t, t.TempDir(), "still")
	_, err := reg.Register(city, "", SourceInit)
	require.NoError(t, err)
	// Bring city.json to the state that rebuilding no longer changes.
	for range 2 {
		previous, err := citybuild.Load(city)
		require.NoError(t, err)
		built, _, _, err := citybuild.Rebuild(city, previous)
		require.NoError(t, err)
		require.NoError(t, citybuild.Write(city, built))
	}
	old := time.Now().Add(-time.Hour)
	file := filepath.Join(city, ".agentcity", "city.json")
	require.NoError(t, os.Chtimes(file, old, old))

	startDaemon(t, reg, t.TempDir()).serves(t, "still")

	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.WithinDuration(t, old, info.ModTime(), time.Second)
}

func TestOnlyOneDaemonRuns(t *testing.T) {
	reg := Open(t.TempDir())
	startDaemon(t, reg, t.TempDir())
	err := Run(context.Background(), SupervisorOptions{Registry: reg, Discovery: DiscoveryOptions{Home: t.TempDir()}})
	require.ErrorIs(t, err, ErrAlreadyRunning)
}

func TestRunReportsAPortItCannotBind(t *testing.T) {
	reg := Open(t.TempDir())
	err := Run(context.Background(), SupervisorOptions{Registry: reg, Host: "203.0.113.1"})
	require.Error(t, err)
	_, running, err := Running(reg.dir)
	require.NoError(t, err)
	assert.False(t, running)
}
