package city

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// conventionalDirNames are bare gitignore entries that almost always name directories.
var conventionalDirNames = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"out":          true,
	"coverage":     true,
	"target":       true,
	".git":         true,
	".next":        true,
	".cache":       true,
	".turbo":       true,
	".vercel":      true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
}

// parseGitignoreDirectoryPatterns returns gitignore lines that name directories.
// Comments, blanks, negations, and file-only patterns such as *.log are skipped.
func parseGitignoreDirectoryPatterns(content string) []string {
	seen := map[string]bool{}
	var out []string
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		pattern, ok := directoryIgnorePattern(sc.Text())
		if !ok || seen[pattern] {
			continue
		}
		seen[pattern] = true
		out = append(out, pattern)
	}
	return out
}

func directoryIgnorePattern(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", false
	}
	if strings.HasPrefix(trimmed, "!") {
		return "", false
	}
	if isAgentcityEphemeralPattern(trimmed) {
		return "", false
	}

	raw := trimmed
	dirOnly := strings.HasSuffix(raw, "/")
	body := strings.TrimSuffix(raw, "/")
	body = strings.TrimPrefix(body, "/")
	if body == "" {
		return "", false
	}

	if dirOnly {
		return raw, true
	}
	if isConventionalDirName(body) {
		return raw, true
	}
	return "", false
}

func isAgentcityEphemeralPattern(pattern string) bool {
	p := strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/")
	for _, line := range agentcityIgnoreLines {
		if p == strings.TrimSuffix(line, "/") {
			return true
		}
	}
	return strings.HasPrefix(p, ".agentcity/")
}

func isConventionalDirName(body string) bool {
	if strings.ContainsAny(body, "*?[") {
		return false
	}
	base := body
	if i := strings.LastIndex(body, "/"); i >= 0 {
		base = body[i+1:]
	}
	return conventionalDirNames[base]
}

func directoryPatternBasename(pattern string) string {
	p := strings.TrimSpace(pattern)
	p = strings.TrimPrefix(p, "!")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return ""
	}
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return p
}

func mergeHiddenFolders(base []string, patterns []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(base)+len(patterns))
	for _, name := range base {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	for _, pattern := range patterns {
		name := directoryPatternBasename(pattern)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func readGitignoreIfPresent(root string) (content string, exists bool, err error) {
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path) //nolint:gosec // path is city root .gitignore
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read .gitignore: %w", err)
	}
	return string(data), true, nil
}

// importGitignoreDirectoryIgnores copies directory patterns from a pre-existing
// .gitignore into .agentcityignore. Idempotent; does not create .gitignore.
func importGitignoreDirectoryIgnores(root string, patterns []string) error {
	if len(patterns) == 0 {
		return nil
	}
	path := filepath.Join(root, ".agentcityignore")
	existing := map[string]bool{}
	var body strings.Builder
	data, err := os.ReadFile(path) //nolint:gosec // path is city root .agentcityignore
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .agentcityignore: %w", err)
	}
	if err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			line := sc.Text()
			body.WriteString(line)
			body.WriteByte('\n')
			existing[strings.TrimSpace(line)] = true
		}
		if scanErr := sc.Err(); scanErr != nil {
			return fmt.Errorf("read .agentcityignore: %w", scanErr)
		}
	}

	var toAdd []string
	for _, pattern := range patterns {
		if !existing[pattern] {
			toAdd = append(toAdd, pattern)
		}
	}
	if len(toAdd) == 0 {
		return nil
	}
	if body.Len() > 0 && !strings.HasSuffix(body.String(), "\n") {
		body.WriteByte('\n')
	}
	if body.Len() == 0 {
		body.WriteString("# Imported from .gitignore directory entries\n")
	}
	for _, pattern := range toAdd {
		body.WriteString(pattern)
		body.WriteByte('\n')
	}
	return atomicWrite(path, []byte(body.String()), 0o644)
}
