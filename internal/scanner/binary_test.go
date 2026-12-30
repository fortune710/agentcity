package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsBinaryByExtension(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"doc.pdf", true},
		{"x.docx", true},
		{"x.xlsx", true},
		{"x.pptx", true},
		{"img.png", true},
		{"img.jpg", true},
		{"a.mp3", true},
		{"a.mp4", true},
		{"a.zip", true},
		{"a.tar.gz", true},
		{"main.go", false},
		{"app.ts", false},
		{"readme.md", false},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, IsSkippedByExtension(tc.name), tc.name)
	}
}

func TestIsBinaryBySniff(t *testing.T) {
	dir := t.TempDir()
	nulFile := filepath.Join(dir, "nul.bin")
	require.NoError(t, os.WriteFile(nulFile, []byte("hello\x00world"), 0o600))
	assert.True(t, IsBinaryFile(nulFile))

	badUTF := filepath.Join(dir, "bad.txt")
	require.NoError(t, os.WriteFile(badUTF, []byte{0xff, 0xfe, 0xfd}, 0o600))
	assert.True(t, IsBinaryFile(badUTF))

	ok := filepath.Join(dir, "ok.go")
	require.NoError(t, os.WriteFile(ok, []byte("package main\n"), 0o600))
	assert.False(t, IsBinaryFile(ok))
}
