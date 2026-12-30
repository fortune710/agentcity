package metrics

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode"
)

// CountLOC returns real code lines for path/content, excluding blanks, comments,
// generated files, and minified JS/CSS.
func CountLOC(path string, src []byte) int {
	base := filepath.Base(path)
	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.css") {
		return 0
	}
	if strings.HasSuffix(lower, ".pb.go") {
		return 0
	}
	head := src
	if len(head) > 512 {
		head = head[:512]
	}
	if bytes.Contains(bytes.ToLower(head), []byte("code generated")) && bytes.Contains(bytes.ToLower(head), []byte("do not edit")) {
		return 0
	}

	lang := DetectLanguage(path)
	lines := strings.Split(string(src), "\n")
	inBlock := false
	count := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch lang {
		case "py":
			if strings.HasPrefix(trimmed, "#") {
				continue
			}
		case "sql", "md", "yaml", "json", "other":
			if lang == "sql" && strings.HasPrefix(trimmed, "--") {
				continue
			}
			if lang == "yaml" && strings.HasPrefix(trimmed, "#") {
				continue
			}
		default:
			if inBlock {
				if idx := strings.Index(trimmed, "*/"); idx >= 0 {
					inBlock = false
					rest := strings.TrimSpace(trimmed[idx+2:])
					if rest == "" || strings.HasPrefix(rest, "//") {
						continue
					}
					trimmed = rest
				} else {
					continue
				}
			}
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if strings.HasPrefix(trimmed, "/*") {
				if !strings.Contains(trimmed, "*/") {
					inBlock = true
				}
				continue
			}
		}
		if isBlankish(trimmed) {
			continue
		}
		count++
	}
	return count
}

func isBlankish(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
