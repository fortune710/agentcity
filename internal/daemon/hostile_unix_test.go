//go:build unix

package daemon

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestACityFileThatLeadsToADeviceIsRefused(t *testing.T) {
	root := project(t, t.TempDir(), "device")
	require.NoError(t, os.Remove(cityFile(root)))
	require.NoError(t, os.Symlink("/dev/zero", cityFile(root)))
	_, _, err := (&supervisor{}).buildCity(&worker{city: City{Path: root, Source: SourceDiscovery}})
	require.ErrorContains(t, err, "not a regular file")
}
