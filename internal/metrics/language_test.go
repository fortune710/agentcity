package metrics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetectLanguage(t *testing.T) {
	assert.Equal(t, "go", DetectLanguage("a.go"))
	assert.Equal(t, "ts", DetectLanguage("a.ts"))
	assert.Equal(t, "tsx", DetectLanguage("a.tsx"))
	assert.Equal(t, "js", DetectLanguage("a.js"))
	assert.Equal(t, "py", DetectLanguage("a.py"))
	assert.Equal(t, "rs", DetectLanguage("a.rs"))
	assert.Equal(t, "sql", DetectLanguage("a.sql"))
	assert.Equal(t, "md", DetectLanguage("a.md"))
	assert.Equal(t, "json", DetectLanguage("a.json"))
	assert.Equal(t, "yaml", DetectLanguage("a.yaml"))
	assert.Equal(t, "yaml", DetectLanguage("a.yml"))
	assert.Equal(t, "other", DetectLanguage("a.txt"))
}
