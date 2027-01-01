// Package pathutil holds small filesystem path helpers.
package pathutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Resolve returns the absolute path abs with symlinks resolved as far as the
// path exists, so that a deleted file keeps the location it had.
func Resolve(abs string) string {
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return abs
	}
	return filepath.Join(Resolve(parent), filepath.Base(abs))
}

// Within returns path relative to root, with forward slashes, if path is root
// or lies inside it.
func Within(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		if foldCase {
			return withinFolded(root, path)
		}
		return "", false
	}
	return rel, true
}

// foldCase is set where the default filesystem ignores letter case. Windows is
// left out because filepath.Rel already ignores it there.
var foldCase = runtime.GOOS == "darwin"

// withinFolded is Within for spellings that differ in case. The disk decides,
// because a volume can be case-sensitive.
func withinFolded(root, path string) (string, bool) {
	sep := string(filepath.Separator)
	parts := strings.Split(filepath.Clean(path), sep)
	depth := len(strings.Split(filepath.Clean(root), sep))
	if len(parts) < depth {
		return "", false
	}
	prefix := strings.Join(parts[:depth], sep)
	if !strings.EqualFold(prefix, filepath.Clean(root)) {
		return "", false
	}
	prefixInfo, prefixErr := os.Stat(prefix)
	rootInfo, rootErr := os.Stat(root)
	if prefixErr != nil || rootErr != nil || !os.SameFile(prefixInfo, rootInfo) {
		return "", false
	}
	if len(parts) == depth {
		return ".", true
	}
	return strings.Join(parts[depth:], "/"), true
}
