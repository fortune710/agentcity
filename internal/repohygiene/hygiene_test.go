package repohygiene_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// repoRoot walks up from this test file's package dir to the module root.
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	require.NoError(t, err)
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "go.mod not found walking from %s", wd)
		dir = parent
	}
}

func TestCLAUDESymlink(t *testing.T) {
	root := repoRoot(t)
	claude := filepath.Join(root, "CLAUDE.md")
	info, err := os.Lstat(claude)
	require.NoError(t, err)
	require.True(t, info.Mode()&os.ModeSymlink != 0, "CLAUDE.md must be a symlink")
	target, err := os.Readlink(claude)
	require.NoError(t, err)
	require.Equal(t, "AGENTS.md", target)
}

func TestCodeRabbitAnyBase(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ".coderabbit.yaml"))
	require.NoError(t, err)

	var doc struct {
		Reviews struct {
			AutoReview struct {
				Enabled      bool     `yaml:"enabled"`
				Drafts       bool     `yaml:"drafts"`
				BaseBranches []string `yaml:"base_branches"`
			} `yaml:"auto_review"`
		} `yaml:"reviews"`
	}
	require.NoError(t, yaml.Unmarshal(data, &doc))
	require.True(t, doc.Reviews.AutoReview.Enabled)
	require.False(t, doc.Reviews.AutoReview.Drafts)
	require.Contains(t, doc.Reviews.AutoReview.BaseBranches, ".*")
}

func TestAgentsMentionsMergeOrder(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	require.NoError(t, err)
	text := string(data)
	require.True(t, strings.Contains(text, "[P<phase> <n>/<total>]") || strings.Contains(text, "`[P<phase> <n>/<total>]`"),
		"AGENTS.md must document merge-order PR titles")
	require.Contains(t, text, "error-boundaries")
	require.Contains(t, text, "no-array-index-key")
}
