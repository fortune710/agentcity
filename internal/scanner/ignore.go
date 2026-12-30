package scanner

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// IgnoreMatcher layers built-in defaults, .gitignore, and .agentcityignore.
type IgnoreMatcher struct {
	patterns []string
}

var defaultIgnores = []string{
	"node_modules/", "vendor/", "build/", "dist/", "out/",
	".git/", ".next/", ".cache/", ".turbo/", ".vercel/",
	"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "Cargo.lock", "poetry.lock",
	"*.min.js", "*.min.css",
}

// NewIgnoreMatcher loads ignore rules for root.
func NewIgnoreMatcher(root string) (*IgnoreMatcher, error) {
	m := &IgnoreMatcher{patterns: append([]string{}, defaultIgnores...)}
	for _, name := range []string{".gitignore", ".agentcityignore"} {
		path := filepath.Join(root, name)
		f, err := os.Open(path) //nolint:gosec
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("open %s: %w", name, err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			m.patterns = append(m.patterns, line)
		}
		_ = f.Close()
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
	}
	return m, nil
}

// Match reports whether relPath should be ignored.
func (m *IgnoreMatcher) Match(relPath string) bool {
	rel := filepath.ToSlash(relPath)
	base := filepath.Base(rel)
	for _, p := range m.patterns {
		if matchIgnore(p, rel, base) {
			return true
		}
	}
	// Hidden directories (except "." itself)
	for _, part := range strings.Split(rel, "/") {
		if part != "." && strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func matchIgnore(pattern, rel, base string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return false
	}
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimPrefix(p, "/")
	if strings.Contains(p, "*") {
		ok, _ := filepath.Match(p, base)
		if ok {
			return true
		}
		ok, _ = filepath.Match(p, rel)
		return ok
	}
	if dirOnly {
		return rel == p || strings.HasPrefix(rel, p+"/")
	}
	return rel == p || base == p || strings.HasPrefix(rel, p+"/")
}
