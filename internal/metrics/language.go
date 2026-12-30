package metrics

import (
	"path/filepath"
	"strings"
)

// DetectLanguage returns a canonical language ID.
func DetectLanguage(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return "go"
	case ".ts":
		return "ts"
	case ".tsx":
		return "tsx"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "js"
	case ".py":
		return "py"
	case ".rs":
		return "rs"
	case ".sql":
		return "sql"
	case ".md", ".mdx":
		return "md"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	default:
		return "other"
	}
}
