package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInstallDetectedProjectHooksPreservesAndIsIdempotent(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".claude"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	claude := filepath.Join(root, ".claude", "settings.json")
	cursor := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(claude, []byte(`{"permissions":{"allow":["Bash"]},"hooks":{"PreToolUse":[{"matcher":"Existing"}]}}`), 0o600))
	require.NoError(t, os.WriteFile(cursor, []byte(`{"version":1,"hooks":{"stop":[{"command":"existing-hook"}]}}`), 0o600))
	require.NoError(t, InstallProjectHooks(root))
	firstClaude, err := os.ReadFile(claude)
	require.NoError(t, err)
	firstCursor, err := os.ReadFile(cursor)
	require.NoError(t, err)
	require.Contains(t, string(firstClaude), "Existing")
	require.Contains(t, string(firstClaude), "/hooks/claude")
	require.Contains(t, string(firstCursor), "existing-hook")
	require.Contains(t, string(firstCursor), "agentcity hook cursor")
	require.NoError(t, InstallProjectHooks(root))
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
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	path := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"hooks":"bad"}`), 0o600))
	require.Error(t, InstallProjectHooks(root))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, `{"hooks":"bad"}`, string(got))
}

func TestInstallProjectHooksValidatesAllBeforeWriting(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	for _, dir := range []string{".claude", ".cursor"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0o755))
	}
	claude := filepath.Join(root, ".claude", "settings.json")
	cursor := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(claude, []byte(`{"permissions":{}}`), 0o600))
	require.NoError(t, os.WriteFile(cursor, []byte(``), 0o600))
	require.Error(t, InstallProjectHooks(root))
	got, err := os.ReadFile(claude)
	require.NoError(t, err)
	require.Equal(t, `{"permissions":{}}`, string(got))
}

func TestInstallProjectHooksRejectsSymlinkConfig(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	target := filepath.Join(root, "target.json")
	require.NoError(t, os.WriteFile(target, []byte(`{}`), 0o600))
	path := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.Symlink(target, path))
	require.Error(t, InstallProjectHooks(root))
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSymlink)
}

func TestInstallProjectHooksRejectsSymlinkDirectory(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	external := t.TempDir()
	require.NoError(t, os.Symlink(external, filepath.Join(root, ".cursor")))
	require.Error(t, InstallProjectHooks(root))
	_, err := os.Stat(filepath.Join(external, "hooks.json"))
	require.True(t, os.IsNotExist(err))
}

func TestGenericAgentsDirectoryAloneDoesNotDetectAntigravity(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".agents"), 0o755))
	require.NoError(t, InstallProjectHooks(root))
	_, err := os.Stat(filepath.Join(root, ".agents", "hooks.json"))
	require.True(t, os.IsNotExist(err))
}

func TestInstallDoesNotOverwriteConfigChangedAfterPlanning(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	path := filepath.Join(root, ".cursor", "hooks.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"hooks":{}}`), 0o600))
	planned, err := planProjectHooks(root)
	require.NoError(t, err)
	require.Len(t, planned, 1)
	changed := []byte(`{"version":1,"hooks":{"stop":[{"command":"new-user-hook"}]}}`)
	require.NoError(t, os.WriteFile(path, changed, 0o600))
	require.Error(t, writeProjectHookConfig(planned[0]))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, changed, got)
}

func TestInstallDoesNotOverwriteConfigCreatedAfterPlanning(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o755))
	planned, err := planProjectHooks(root)
	require.NoError(t, err)
	require.Len(t, planned, 1)
	path := filepath.Join(root, ".cursor", "hooks.json")
	created := []byte(`{"version":1,"hooks":{}}`)
	require.NoError(t, os.WriteFile(path, created, 0o600))
	require.Error(t, writeProjectHookConfig(planned[0]))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, created, got)
}
