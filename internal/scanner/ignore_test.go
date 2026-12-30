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
		"apps/web/node_modules/pkg/x.js",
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

func TestIgnoreNestedDefaultDirectories(t *testing.T) {
	m, err := NewIgnoreMatcher(t.TempDir())
	require.NoError(t, err)
	assert.True(t, m.Match("services/api/vendor/mod/x.go"))
	assert.True(t, m.Match("pkg/build/out.js"))
	assert.True(t, m.Match("apps/web/dist/bundle.js"))
	assert.True(t, m.Match("tools/out/a.go"))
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

func TestIgnoreNestedGitignoreScoped(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg", ".gitignore"), []byte("generated.go\n"), 0o600))
	m, err := NewIgnoreMatcher(dir)
	require.NoError(t, err)
	assert.True(t, m.Match("pkg/generated.go"))
	assert.False(t, m.Match("generated.go"))
	assert.False(t, m.Match("other/generated.go"))
}

func TestIgnoreGitignoreSemantics(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.log\n!keep.log\n/main.go\nfile?.go\nsrc/**/test.go\n"), 0o600))
	m, err := NewIgnoreMatcher(dir)
	require.NoError(t, err)
	assert.True(t, m.Match("app.log"))
	assert.False(t, m.Match("keep.log"))
	assert.True(t, m.Match("main.go"))
	assert.False(t, m.Match("src/main.go"))
	assert.True(t, m.Match("file1.go"))
	assert.True(t, m.Match("src/a/b/test.go"))
}

func TestIgnoreHiddenDirectoriesNotDotfiles(t *testing.T) {
	m, err := NewIgnoreMatcher(t.TempDir())
	require.NoError(t, err)
	assert.True(t, m.Match(".github/workflows/ci.yml"))
	assert.True(t, m.Match(".git/config"))
	assert.False(t, m.Match(".eslintrc.js"))
	assert.False(t, m.Match("src/.eslintrc.js"))
	assert.True(t, m.Match("src/.hidden/file.go"))
}

func TestIgnoreDirectoryOnlyRules(t *testing.T) {
	m, err := NewIgnoreMatcher(t.TempDir())
	require.NoError(t, err)
	assert.True(t, m.MatchPath("build", true))
	assert.True(t, m.Match("build/out.js"))
	assert.False(t, m.MatchPath("build", false))
}
