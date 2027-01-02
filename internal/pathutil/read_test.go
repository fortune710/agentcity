package pathutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadRegularTakesOnlySmallEnoughFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	require.NoError(t, os.WriteFile(file, []byte("12345"), 0o600))

	data, err := ReadRegular(file, 5)
	require.NoError(t, err)
	assert.Equal(t, "12345", string(data))
	_, err = ReadRegular(file, 4)
	require.ErrorContains(t, err, "too large")
	_, err = ReadRegular(dir, 5)
	require.ErrorContains(t, err, "not a regular file")
	_, err = ReadRegular(filepath.Join(dir, "gone"), 5)
	require.ErrorIs(t, err, fs.ErrNotExist)
}
