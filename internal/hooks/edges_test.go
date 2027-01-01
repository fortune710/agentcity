package hooks

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapHookEvent(t *testing.T) {
	cases := []struct {
		hint RawHint
		want string
	}{
		{RawHint{HookEvent: "SessionEnd"}, TypeIdle},
		{RawHint{HookEvent: "pre_tool_use", Tool: "Edit"}, TypeIntent},
		{RawHint{HookEvent: "PreToolUse", Tool: "Read"}, ""},
		{RawHint{HookEvent: "post_tool_use", Tool: "bash", Command: "pytest -q"}, TypeTesting},
		{RawHint{HookEvent: "PostToolUse", Tool: "bash", Command: "ls"}, ""},
		{RawHint{HookEvent: "UserPromptSubmit"}, ""},
		{RawHint{HookEvent: "custom", Command: "jest"}, TypeTesting},
		{RawHint{HookEvent: "custom", File: "a.go"}, TypeIntent},
		{RawHint{HookEvent: "custom"}, ""},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, mapHookEvent(tc.hint), "%+v", tc.hint)
	}
}

func TestNormalizerFollowsRootAndIndexUpdates(t *testing.T) {
	root := t.TempDir()
	n := DefaultNormalizer(Options{})
	n.SetRoot(root)
	n.SetIndex(MapIndex{"a.go": "b_indexed"})

	evs, _, err := n.Normalize(AgentStub, []byte(`{"hook_event_name":"PreToolUse","tool_name":"Edit","tool_input":{"file_path":"a.go"}}`))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, "b_indexed", evs[0].BuildingID)
}

func TestHandlerRejectsBadRequests(t *testing.T) {
	h := NewHandler(HandlerOptions{Normalizer: DefaultNormalizer(Options{Root: t.TempDir()})})
	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/hooks/claude", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "/hooks", "{}", http.StatusNotFound},
		{http.MethodPost, "/hooks/nobody", "{}", http.StatusNotFound},
		{http.MethodPost, "/hooks/claude", "nope", http.StatusBadRequest},
		{http.MethodPost, "/hooks/portable", "{}", http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		assert.Equal(t, tc.want, rec.Code, "%s %s %s", tc.method, tc.path, tc.body)
	}
}

func TestValidateProjectHooksReportsBadConfig(t *testing.T) {
	isolateAgents(t)
	root := t.TempDir()
	require.NoError(t, ValidateProjectHooks(root))
	require.NoError(t, os.Mkdir(filepath.Join(root, ".cursor"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".cursor", "hooks.json"), []byte(`nope`), 0o600))
	require.Error(t, ValidateProjectHooks(root))
}
