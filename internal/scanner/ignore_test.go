package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIgnoreDefaults(t *testing.T) {
	m, err := NewIgnoreMatcher(t.TempDir())
	require.NoError(t, err)
	for _, p := range []string{
		"node_modules/pkg/index.js",
		"vendor/github.com/x/y.go",
		"build/out.js",
		"dist/bundle.js",
		"out/a.go",
		".git/config",
		".next/cache",
		".cache/x",
		"package-lock.json",
		"pnpm-lock.yaml",
		"yarn.lock",
		"go.sum",
		"Cargo.lock",
	} {
		assert.True(t, m.Match(p), p)
	}
	assert.False(t, m.Match("cmd/agentcity/main.go"))
}

func TestIgnoreGitignoreAndAgentcityignore(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("tmp/\n*.log\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".agentcityignore"), []byte("secrets/\n"), 0o600))
	m, err := NewIgnoreMatcher(dir)
	require.NoError(t, err)
	assert.True(t, m.Match("tmp/a.txt"))
	assert.True(t, m.Match("app.log"))
	assert.True(t, m.Match("secrets/token"))
	assert.False(t, m.Match("src/app.go"))
}
