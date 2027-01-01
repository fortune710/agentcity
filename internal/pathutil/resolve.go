// Package pathutil holds small filesystem path helpers.
package pathutil

import (
	"path/filepath"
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
		return "", false
	}
	return rel, true
}
