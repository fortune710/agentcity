package filelock

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOneExclusiveHolderAtATime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, err := Exclusive(path, false)
	require.NoError(t, err)
	_, err = Exclusive(path, false)
	require.ErrorIs(t, err, ErrLocked)
	_, err = Shared(path)
	require.ErrorIs(t, err, ErrLocked)
	unlock()

	first, err := Shared(path)
	require.NoError(t, err)
	second, err := Shared(path)
	require.NoError(t, err, "checks do not get in each other's way")
	first()
	second()
	again, err := Exclusive(path, true)
	require.NoError(t, err)
	again()
	_, err = Exclusive(filepath.Join(path, "under-a-file"), false)
	assert.Error(t, err)
}
