//go:build unix

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A cloned repository can make city.json a link to a pipe or an endless device.
func TestDiscoverIgnoresCityFilesThatAreNotRegularFiles(t *testing.T) {
	home := resolvedTempDir(t)
	pipe := filepath.Join(home, "code", "pipe", ".agentcity")
	require.NoError(t, os.MkdirAll(pipe, 0o750))
	require.NoError(t, syscall.Mkfifo(filepath.Join(pipe, "city.json"), 0o600))
	zero := filepath.Join(home, "code", "zero", ".agentcity")
	require.NoError(t, os.MkdirAll(zero, 0o750))
	require.NoError(t, os.Symlink("/dev/zero", filepath.Join(zero, "city.json")))

	done := make(chan []Found, 1)
	go func() {
		found, err := Discover(context.Background(), DiscoveryOptions{Home: home})
		assert.NoError(t, err)
		done <- found
	}()
	select {
	case found := <-done:
		assert.Empty(t, found)
	case <-time.After(10 * time.Second):
		t.Fatal("discovery is stuck reading a city.json")
	}
}
