package hooks

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
)

func TestNormalizePathAbsoluteToBuildingID(t *testing.T) {
	root := t.TempDir()
	rel := "internal/hooks/handler.go"
	abs := filepath.Join(root, filepath.FromSlash(rel))
	id := city.NewBuildingID(rel)
	n := NewNormalizer(Options{
		Root:     root,
		CityID:   "cty_test",
		Index:    MapIndex{rel: id},
		Adapters: []Adapter{StubAdapter{}},
	})

	raw := stubJSON(t, "PreToolUse", "Edit", abs, "", "sess-1", root)
	evs, _, err := n.Normalize(AgentStub, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, TypeIntent, evs[0].Type)
	assert.Equal(t, rel, evs[0].File)
	assert.Equal(t, id, evs[0].BuildingID)
	assert.Equal(t, "sess-1", evs[0].SessionID)
}

func TestNormalizeRelativePathAgainstCwd(t *testing.T) {
	root := t.TempDir()
	rel := "cmd/agentcity/up.go"
	n := DefaultNormalizer(Options{Root: root, Index: MapIndex{}})
	raw := stubJSON(t, "PostToolUse", "Write", rel, "", "s2", root)
	evs, _, err := n.Normalize(AgentStub, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, TypeEdited, evs[0].Type)
	assert.Equal(t, rel, evs[0].File)
	assert.Equal(t, city.NewBuildingID(rel), evs[0].BuildingID)
}

func TestNormalizeUnknownAgent(t *testing.T) {
	n := DefaultNormalizer(Options{})
	_, _, err := n.Normalize("nope", json.RawMessage(`{}`))
	require.ErrorIs(t, err, ErrUnknownAgent)
}

func TestNormalizeMalformedJSONViaStub(t *testing.T) {
	n := DefaultNormalizer(Options{})
	_, _, err := n.Normalize(AgentStub, json.RawMessage(`{"hook_event_name":`))
	require.Error(t, err)
	require.ErrorIs(t, err, ErrMalformedPayload)
}

func TestNormalizeBashTestRunnersEmitTesting(t *testing.T) {
	cases := []string{
		"vitest run",
		"npx jest --coverage",
		"pytest -q",
		"go test ./...",
		"cd web && vitest run",
	}
	n := DefaultNormalizer(Options{Root: t.TempDir()})
	for _, cmd := range cases {
		t.Run(cmd, func(t *testing.T) {
			raw := stubJSON(t, "PostToolUse", "Bash", "", cmd, "sess-test", "")
			evs, _, err := n.Normalize(AgentStub, raw)
			require.NoError(t, err)
			require.Len(t, evs, 1)
			assert.Equal(t, TypeTesting, evs[0].Type)
			assert.Equal(t, "Bash", evs[0].Tool)
		})
	}
}

func TestNormalizeNonMatchingFileIgnored(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.go")
	n := DefaultNormalizer(Options{Root: root})
	raw := stubJSON(t, "PreToolUse", "Edit", outside, "", "s", root)
	evs, _, err := n.Normalize(AgentStub, raw)
	require.NoError(t, err)
	assert.Empty(t, evs)
}

func TestNormalizeStopEmitsIdle(t *testing.T) {
	n := DefaultNormalizer(Options{})
	raw := stubJSON(t, "Stop", "", "", "", "sess-idle", "")
	evs, _, err := n.Normalize(AgentStub, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, TypeIdle, evs[0].Type)
	assert.Equal(t, "sess-idle", evs[0].SessionID)
	assert.Empty(t, evs[0].File)
}

func TestNormalizeMoveHint(t *testing.T) {
	root := t.TempDir()
	n := DefaultNormalizer(Options{Root: root})
	payload := map[string]any{
		"hook_event_name": "PreToolUse",
		"session_id":      "mv",
		"tool_name":       "Edit",
		"cwd":             root,
		"tool_input": map[string]string{
			"file_path":   "old/a.go",
			"target_path": "new/a.go",
		},
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	evs, moves, err := n.Normalize(AgentStub, raw)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	require.Len(t, moves, 1)
	assert.Equal(t, "old/a.go", moves[0].From)
	assert.Equal(t, "new/a.go", moves[0].To)
	assert.Equal(t, "new/a.go", evs[0].MoveTarget)
}

func TestNormalizeLogsStructuredFields(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	prev := logging.L()
	logging.SetDefault(zap.New(core))
	t.Cleanup(func() { logging.SetDefault(prev) })

	root := t.TempDir()
	n := DefaultNormalizer(Options{Root: root, CityID: "cty_log"})
	raw := stubJSON(t, "PreToolUse", "Edit", "main.go", "", "s", root)
	_, _, err := n.Normalize(AgentStub, raw)
	require.NoError(t, err)

	entries := logs.FilterMessage("hook.normalized").All()
	require.NotEmpty(t, entries)
	fields := fieldMap(entries[0])
	assert.Equal(t, "hook.normalized", fields["event"])
	assert.Equal(t, AgentStub, fields["agent"])
	assert.Equal(t, "cty_log", fields["city_id"])
}

func stubJSON(t *testing.T, event, tool, file, cmd, session, cwd string) json.RawMessage {
	t.Helper()
	payload := map[string]any{
		"hook_event_name": event,
		"session_id":      session,
		"tool_name":       tool,
		"cwd":             cwd,
		"tool_input": map[string]string{
			"file_path": file,
			"command":   cmd,
		},
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	return raw
}

func fieldMap(e observer.LoggedEntry) map[string]string {
	out := map[string]string{}
	for _, f := range e.Context {
		if f.Type == zapcore.StringType {
			out[f.Key] = f.String
		}
	}
	return out
}
