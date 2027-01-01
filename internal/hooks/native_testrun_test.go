package hooks

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNativeFallbacksReportTestRuns(t *testing.T) {
	root := t.TempDir()
	n := DefaultNormalizer(Options{Root: root})
	for agent, file := range map[string]string{
		AgentAntigravity: "antigravity_post_command_test.json",
		AgentCursor:      "cursor_post_shell_test.json",
	} {
		raw := mustRewriteCwd(t, filepath.Join("testdata", file), root)
		evs, _, err := n.Normalize(agent, raw)
		require.NoError(t, err)
		require.Len(t, evs, 1, agent)
		assert.Equal(t, TypeTesting, evs[0].Type, agent)
	}
}

// An adapter can only report a test run if the installed template invokes it for the shell tool.
func TestNativeTemplatesMatchShellTools(t *testing.T) {
	cases := []struct {
		name, event, tool string
		config            []byte
	}{
		{AgentCodex, "PostToolUse", "Bash", CodexHooksJSON},
		{AgentAntigravity, "PostToolUse", "run_command", AntigravityHooksJSON},
		{AgentCursor, "postToolUse", "Shell", CursorHooksJSON},
	}
	for _, tc := range cases {
		var cfg struct {
			Hooks map[string][]struct {
				Matcher string `json:"matcher"`
			} `json:"hooks"`
		}
		require.NoError(t, json.Unmarshal(tc.config, &cfg))
		matched := false
		for _, group := range cfg.Hooks[tc.event] {
			matched = matched || regexp.MustCompile(group.Matcher).MatchString(tc.tool)
		}
		assert.True(t, matched, "%s %s does not match %s", tc.name, tc.event, tc.tool)
	}
}
