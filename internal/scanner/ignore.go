package scanner

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// IgnoreMatcher layers built-in defaults, nested .gitignore, and .agentcityignore.
type IgnoreMatcher struct {
	patterns []ignorePattern
}

type ignorePattern struct {
	pat      string
	base     string // ignore-file directory relative to root ("" = root)
	negate   bool
	dirOnly  bool
	anchored bool
}

var defaultIgnores = []string{
	"node_modules/", "vendor/", "build/", "dist/", "out/",
	".git/", ".next/", ".cache/", ".turbo/", ".vercel/",
	"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "Cargo.lock", "poetry.lock",
	"*.min.js", "*.min.css",
}

// NewIgnoreMatcher loads ignore rules for root (defaults + nested ignore files).
func NewIgnoreMatcher(root string) (*IgnoreMatcher, error) {
	m := &IgnoreMatcher{}
	for _, line := range defaultIgnores {
		m.patterns = append(m.patterns, parseIgnorePattern(line, ""))
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			name := d.Name()
			// Do not descend into VCS or other hidden directories when searching ignore files.
			if strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if name != ".gitignore" && name != ".agentcityignore" {
			return nil
		}
		base := filepath.ToSlash(filepath.Dir(rel))
		if base == "." {
			base = ""
		}
		return m.loadFile(path, base)
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

// maxIgnoreBytes is far more than any real ignore file.
const maxIgnoreBytes = 1 << 20

func (m *IgnoreMatcher) loadFile(path, base string) error {
	// Opening a pipe would block, and a device has no end. Neither is a list.
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path) //nolint:gosec
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(io.LimitReader(f, maxIgnoreBytes))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m.patterns = append(m.patterns, parseIgnorePattern(line, base))
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

func parseIgnorePattern(line, base string) ignorePattern {
	p := ignorePattern{base: base}
	s := line
	if strings.HasPrefix(s, "!") {
		p.negate = true
		s = s[1:]
	}
	if strings.HasPrefix(s, "/") {
		p.anchored = true
		s = s[1:]
	}
	if strings.HasSuffix(s, "/") {
		p.dirOnly = true
		s = strings.TrimSuffix(s, "/")
	}
	p.pat = s
	return p
}

// Match reports whether a file path should be ignored.
func (m *IgnoreMatcher) Match(relPath string) bool {
	return m.MatchPath(relPath, false)
}

// MatchPath reports whether relPath should be ignored.
func (m *IgnoreMatcher) MatchPath(relPath string, isDir bool) bool {
	rel := filepath.ToSlash(relPath)
	rel = strings.TrimPrefix(rel, "./")
	if strings.HasSuffix(rel, "/") {
		isDir = true
		rel = strings.TrimSuffix(rel, "/")
	}

	ignored := false
	for _, p := range m.patterns {
		if p.matches(rel, isDir) {
			ignored = !p.negate
		}
	}
	if ignored {
		return true
	}
	return hiddenDirectoryIgnored(rel, isDir)
}

func hiddenDirectoryIgnored(rel string, isDir bool) bool {
	parts := strings.Split(rel, "/")
	last := len(parts) - 1
	for i, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if !strings.HasPrefix(part, ".") {
			continue
		}
		if i < last || isDir {
			return true
		}
	}
	return false
}

func (p ignorePattern) matches(rel string, isDir bool) bool {
	if p.pat == "" {
		return false
	}
	target, ok := p.scopedTarget(rel)
	if !ok {
		return false
	}

	if p.dirOnly {
		return matchDirOnly(p.pat, target, isDir, p.anchored)
	}
	return matchPathPattern(p.pat, target, p.anchored)
}

func (p ignorePattern) scopedTarget(rel string) (string, bool) {
	if p.base == "" {
		return rel, true
	}
	if rel == p.base {
		return "", false
	}
	prefix := p.base + "/"
	if !strings.HasPrefix(rel, prefix) {
		return "", false
	}
	return strings.TrimPrefix(rel, prefix), true
}

func matchDirOnly(pat, target string, isDir, anchored bool) bool {
	if isDir {
		if anchored || strings.Contains(pat, "/") {
			return target == pat || strings.HasPrefix(target, pat+"/")
		}
		// Unanchored directory name: match this dir or any nested component.
		if target == pat || strings.HasPrefix(target, pat+"/") {
			return true
		}
		return pathHasComponent(target, pat)
	}
	// File path: directory-only pattern matches contents under the directory,
	// never a regular file whose entire relative path equals the dir name.
	if anchored || strings.Contains(pat, "/") {
		return strings.HasPrefix(target, pat+"/")
	}
	if strings.HasPrefix(target, pat+"/") {
		return true
	}
	parts := strings.Split(target, "/")
	for i, part := range parts[:len(parts)-1] {
		_ = i
		if part == pat {
			return true
		}
	}
	return false
}

func pathHasComponent(path, name string) bool {
	for _, part := range strings.Split(path, "/") {
		if part == name {
			return true
		}
	}
	return false
}

func matchPathPattern(pat, target string, anchored bool) bool {
	if strings.Contains(pat, "**") {
		return matchWithDoubleStar(pat, target, anchored)
	}
	if anchored {
		return matchSegments(pat, target)
	}
	if !strings.Contains(pat, "/") {
		// Unanchored, no slash: match basename only (gitignore).
		return matchSegments(pat, filepath.Base(target))
	}
	// Unanchored with slash: may match in any directory.
	if matchSegments(pat, target) {
		return true
	}
	for i := 0; i < len(target); i++ {
		if target[i] == '/' && matchSegments(pat, target[i+1:]) {
			return true
		}
	}
	return false
}

func matchWithDoubleStar(pat, target string, anchored bool) bool {
	if strings.HasPrefix(pat, "**/") {
		rest := strings.TrimPrefix(pat, "**/")
		if matchPathPattern(rest, target, false) {
			return true
		}
		for i := 0; i < len(target); i++ {
			if target[i] == '/' && matchPathPattern(rest, target[i+1:], true) {
				return true
			}
		}
		return false
	}
	if strings.HasSuffix(pat, "/**") {
		base := strings.TrimSuffix(pat, "/**")
		if anchored {
			return target == base || strings.HasPrefix(target, base+"/")
		}
		return target == base || strings.HasPrefix(target, base+"/") || pathHasComponent(target, filepath.Base(base))
	}
	if idx := strings.Index(pat, "/**/"); idx >= 0 {
		prefix := pat[:idx]
		suffix := pat[idx+4:]
		var candidates []string
		if prefix == "" {
			candidates = []string{target}
		} else if target == prefix {
			return false
		} else if strings.HasPrefix(target, prefix+"/") {
			candidates = []string{strings.TrimPrefix(target, prefix+"/")}
		} else if !anchored {
			return false
		} else {
			return false
		}
		for _, rest := range candidates {
			if matchPathPattern(suffix, rest, false) {
				return true
			}
			for i := 0; i < len(rest); i++ {
				if rest[i] == '/' && matchPathPattern(suffix, rest[i+1:], true) {
					return true
				}
			}
		}
		return false
	}
	return matchSegments(pat, target)
}

// matchSegments matches pattern against path where * and ? do not cross '/'.
func matchSegments(pattern, name string) bool {
	type state struct{ pi, ni int }
	stack := []state{{0, 0}}
	seen := map[state]bool{}
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[s] {
			continue
		}
		seen[s] = true
		pi, ni := s.pi, s.ni
		for {
			if pi == len(pattern) {
				if ni == len(name) {
					return true
				}
				break
			}
			switch pattern[pi] {
			case '*':
				// consume within segment
				stack = append(stack, state{pi + 1, ni}) // empty match
				if ni < len(name) && name[ni] != '/' {
					stack = append(stack, state{pi, ni + 1}) // extend star
				}
				goto next
			case '?':
				if ni >= len(name) || name[ni] == '/' {
					goto next
				}
				pi++
				ni++
			default:
				if ni >= len(name) || name[ni] != pattern[pi] {
					goto next
				}
				pi++
				ni++
			}
		}
	next:
	}
	return false
}
