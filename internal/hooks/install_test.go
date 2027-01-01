package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/logging"
)

func requireInstall(t *testing.T, root string) {
	t.Helper()
	_, err := InstallProjectHooks(root)
	require.NoError(t, err)
}

func requireInstallError(t *testing.T, root string) {
	t.Helper()
	_, err := InstallProjectHooks(root)
	require.Error(t, err)
}

func TestInstallDetectedProjectHooksPreservesAndIsIdempotent(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".claude"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	claude := filepath.Join(root, ".claude", "settings.json")
	cursor := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(claude, []byte(`{"permissions":{"allow":["Bash"]},"hooks":{"PreToolUse":[{"matcher":"Existing"}]}}`), 0o600))
	require.NoError(t, os.WriteFile(cursor, []byte(`{"version":1,"hooks":{"stop":[{"command":"existing-hook"}]}}`), 0o600))
	requireInstall(t, root)
	firstClaude, err := os.ReadFile(claude)
	require.NoError(t, err)
	firstCursor, err := os.ReadFile(cursor)
	require.NoError(t, err)
	require.Contains(t, string(firstClaude), "Existing")
	require.Contains(t, string(firstClaude), "/hooks/claude")
	require.Contains(t, string(firstCursor), "existing-hook")
	require.Contains(t, string(firstCursor), "agentcity hook cursor")
	requireInstall(t, root)
	secondClaude, err := os.ReadFile(claude)
	require.NoError(t, err)
	secondCursor, err := os.ReadFile(cursor)
	require.NoError(t, err)
	require.JSONEq(t, string(firstClaude), string(secondClaude))
	require.JSONEq(t, string(firstCursor), string(secondCursor))
	var v map[string]any
	require.NoError(t, json.Unmarshal(secondCursor, &v))
	_, err = os.Stat(filepath.Join(root, ".codex"))
	require.True(t, os.IsNotExist(err))
}

func TestInstallProjectHooksRejectsInvalidExistingConfig(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	path := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"hooks":"bad"}`), 0o600))
	requireInstallError(t, root)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, `{"hooks":"bad"}`, string(got))
}

func TestInstallProjectHooksValidatesAllBeforeWriting(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	for _, dir := range []string{".claude", ".cursor"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0o755))
	}
	claude := filepath.Join(root, ".claude", "settings.json")
	cursor := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(claude, []byte(`{"permissions":{}}`), 0o600))
	require.NoError(t, os.WriteFile(cursor, []byte(``), 0o600))
	requireInstallError(t, root)
	got, err := os.ReadFile(claude)
	require.NoError(t, err)
	require.Equal(t, `{"permissions":{}}`, string(got))
}

func TestInstallProjectHooksRejectsSymlinkConfig(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	target := filepath.Join(root, "target.json")
	require.NoError(t, os.WriteFile(target, []byte(`{}`), 0o600))
	path := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.Symlink(target, path))
	requireInstallError(t, root)
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSymlink)
}

func TestInstallProjectHooksRejectsSymlinkDirectory(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	external := t.TempDir()
	require.NoError(t, os.Symlink(external, filepath.Join(root, ".cursor")))
	requireInstallError(t, root)
	_, err := os.Stat(filepath.Join(external, "hooks.json"))
	require.True(t, os.IsNotExist(err))
}

func TestGenericAgentsDirectoryAloneDoesNotDetectAntigravity(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".agents"), 0o755))
	requireInstall(t, root)
	_, err := os.Stat(filepath.Join(root, ".agents", "hooks.json"))
	require.True(t, os.IsNotExist(err))
}

func TestInstallDoesNotOverwriteConfigChangedAfterPlanning(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	path := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"hooks":{}}`), 0o600))
	planned, err := planProjectHooks(root)
	require.NoError(t, err)
	require.Len(t, planned, 3)
	changed := []byte(`{"version":1,"hooks":{"stop":[{"command":"new-user-hook"}]}}`)
	require.NoError(t, os.WriteFile(path, changed, 0o600))
	require.Error(t, writeProjectHookConfig(planned[0]))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, changed, got)
}

func TestInstallDoesNotOverwriteConfigCreatedAfterPlanning(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	planned, err := planProjectHooks(root)
	require.NoError(t, err)
	require.Len(t, planned, 3)
	path := filepath.Join(root, ".cursor", "hooks.json")
	created := []byte(`{"version":1,"hooks":{}}`)
	require.NoError(t, os.WriteFile(path, created, 0o600))
	require.Error(t, writeProjectHookConfig(planned[0]))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, created, got)
}

func TestInstallReportsEachConfigAndIsIdempotent(t *testing.T) {
	home, _ := isolateAgents(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".codex"), 0o750))
	root := t.TempDir()

	first, err := InstallProjectHooks(root)
	require.NoError(t, err)
	require.Equal(t, []Installed{
		{Agent: AgentCodex, Path: ".codex/hooks.json", Status: StatusCreated},
		{Agent: AgentPortable, Path: ".agentcity/agent-plugin/plugin.json", Status: StatusCreated},
		{Agent: AgentPortable, Path: ".agentcity/agent-plugin/hooks.json", Status: StatusCreated},
	}, first)

	second, err := InstallProjectHooks(root)
	require.NoError(t, err)
	for _, item := range second {
		require.Equal(t, StatusUnchanged, item.Status, item.Path)
	}
}

func TestInstallWritesTheAgentPluginPackage(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	_, err := InstallProjectHooks(root)
	require.NoError(t, err)

	for _, name := range []string{"plugin.json", "hooks.json"} {
		got, err := os.ReadFile(filepath.Join(root, ".agentcity", "agent-plugin", name))
		require.NoError(t, err)
		want, err := os.ReadFile(filepath.Join("..", "..", "plugins", "agent-plugin", name))
		require.NoError(t, err)
		require.JSONEq(t, string(want), string(got))
	}
}

func TestInstallLogsWhatItWrote(t *testing.T) {
	home, _ := isolateAgents(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o750))
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	_, err := InstallProjectHooks(t.TempDir())
	require.NoError(t, err)

	entries := logs.FilterMessage("hooks.installed").All()
	require.Len(t, entries, 1)
	require.Equal(t, []any{AgentClaude, AgentPortable}, entries[0].ContextMap()["agents"])
}

func TestCheckProjectHooksReportsWithoutWriting(t *testing.T) {
	home, _ := isolateAgents(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o750))
	root := t.TempDir()

	got, err := CheckProjectHooks(root)
	require.NoError(t, err)
	require.Equal(t, []Wiring{{Agent: AgentClaude, Path: ".claude/settings.json"}}, got)
	require.NoDirExists(t, filepath.Join(root, ".claude"))

	requireInstall(t, root)
	got, err = CheckProjectHooks(root)
	require.NoError(t, err)
	require.Equal(t, []Wiring{{Agent: AgentClaude, Path: ".claude/settings.json", Wired: true}}, got)
}
