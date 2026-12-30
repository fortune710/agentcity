package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContentHashKnownDigests(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content []byte
	}{
		{name: "empty", content: []byte{}},
		{name: "package", content: []byte("package a\n")},
		{name: "hello", content: []byte("hello")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".go")
			require.NoError(t, os.WriteFile(path, tc.content, 0o600))
			sum := sha256.Sum256(tc.content)
			want := hex.EncodeToString(sum[:])
			got, err := HashFile(path)
			require.NoError(t, err)
			assert.Equal(t, want, got)
			assert.Len(t, got, 64)
		})
	}
}

func TestContentHashMissingFile(t *testing.T) {
	_, err := HashFile(filepath.Join(t.TempDir(), "missing.go"))
	require.Error(t, err)
}

func TestContentHashDeterministic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	require.NoError(t, os.WriteFile(path, []byte("package a\n"), 0o600))
	h1, err := HashFile(path)
	require.NoError(t, err)
	h2, err := HashFile(path)
	require.NoError(t, err)
	assert.Equal(t, h1, h2)
	assert.Len(t, h1, 64)
}
