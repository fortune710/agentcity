package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var skippedExt = map[string]struct{}{
	".pdf": {}, ".doc": {}, ".docx": {}, ".xls": {}, ".xlsx": {}, ".ppt": {}, ".pptx": {},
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
func IsBinaryContent(data []byte) bool {
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	chunk := data[:limit]
	for _, b := range chunk {
		if b == 0 {
			return true
		}
	}
	return !utf8.Valid(chunk)
}

// IsBinaryFile reads up to 8 KiB and sniffs for binary content.
func IsBinaryFile(path string) bool {
	f, err := os.Open(path) //nolint:gosec
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	return IsBinaryContent(buf[:n])
}
