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
		{"report.rtf", true},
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

func TestIsBinaryTruncatedUTF8AtBoundary(t *testing.T) {
	dir := t.TempDir()
	// 8191 ASCII bytes + multi-byte UTF-8 rune straddling the 8 KiB boundary.
	data := make([]byte, 0, 8193)
	for i := 0; i < 8191; i++ {
		data = append(data, 'a')
	}
	data = append(data, []byte("é")...) // 2-byte rune
	path := filepath.Join(dir, "edge.txt")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	assert.False(t, IsBinaryFile(path))
	assert.False(t, IsBinaryContent(data))

	// Moving é one byte earlier still text.
	data2 := make([]byte, 0, 8192)
	for i := 0; i < 8190; i++ {
		data2 = append(data2, 'a')
	}
	data2 = append(data2, []byte("é")...)
	assert.False(t, IsBinaryContent(data2))
}
