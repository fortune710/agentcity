package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var skippedExt = map[string]struct{}{
	".pdf": {}, ".doc": {}, ".docx": {}, ".xls": {}, ".xlsx": {}, ".ppt": {}, ".pptx": {},
	".rtf": {},
	".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".webp": {}, ".ico": {}, ".bmp": {}, ".svg": {},
	".mp3": {}, ".wav": {}, ".ogg": {}, ".flac": {}, ".mp4": {}, ".mov": {}, ".avi": {}, ".mkv": {}, ".webm": {},
	".zip": {}, ".tar": {}, ".gz": {}, ".tgz": {}, ".bz2": {}, ".7z": {}, ".rar": {},
	".exe": {}, ".dll": {}, ".so": {}, ".dylib": {}, ".class": {}, ".o": {}, ".a": {},
	".woff": {}, ".woff2": {}, ".ttf": {}, ".otf": {}, ".eot": {},
}

// IsSkippedByExtension reports whether path should be skipped based on extension.
func IsSkippedByExtension(path string) bool {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tar.bz2") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(lower))
	_, ok := skippedExt[ext]
	return ok
}

// IsBinaryContent sniffs opening bytes for NUL or invalid UTF-8.
// When data is longer than 8 KiB, an incomplete UTF-8 rune at the 8 KiB boundary
// is ignored (not classified as binary).
func IsBinaryContent(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	window := 8192
	truncated := false
	if len(data) > window {
		truncated = true
	}
	chunk := data
	if len(chunk) > window {
		chunk = data[:window]
	}
	for _, b := range chunk {
		if b == 0 {
			return true
		}
	}
	if truncated {
		// Prefer completing the boundary rune from bytes beyond the window when present.
		if len(data) > window {
			ext := data[:min(len(data), window+4)]
			completed := completeUTF8Window(ext, window)
			return !utf8.Valid(completed)
		}
		return !utf8.Valid(trimIncompleteUTF8Suffix(chunk))
	}
	return !utf8.Valid(chunk)
}

func completeUTF8Window(data []byte, window int) []byte {
	if len(data) <= window {
		return trimIncompleteUTF8Suffix(data)
	}
	// Find start of last rune in the window and take enough bytes to finish it.
	i := window - 1
	for i > 0 && data[i]&0xC0 == 0x80 {
		i--
	}
	r, size := utf8.DecodeRune(data[i:])
	if r == utf8.RuneError && size == 1 && !utf8.FullRune(data[i:]) {
		// Need more bytes; include up to 4 from i.
		end := i + utf8.UTFMax
		if end > len(data) {
			end = len(data)
		}
		if utf8.FullRune(data[i:end]) {
			return data[:end]
		}
		return data[:i]
	}
	if i+size <= len(data) {
		return data[:max(window, i+size)]
	}
	return data[:window]
}

func trimIncompleteUTF8Suffix(chunk []byte) []byte {
	if len(chunk) == 0 {
		return chunk
	}
	i := len(chunk) - 1
	for i > 0 && chunk[i]&0xC0 == 0x80 {
		i--
	}
	if !utf8.FullRune(chunk[i:]) {
		return chunk[:i]
	}
	return chunk
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// IsBinaryFile reads up to 8 KiB (plus bytes to finish a trailing rune) and sniffs.
func IsBinaryFile(path string) bool {
	f, err := os.Open(path) //nolint:gosec
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 8192+4)
	n, _ := f.Read(buf)
	return IsBinaryContent(buf[:n])
}
