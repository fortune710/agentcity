package hooks

import (
	"encoding/json"
	"testing"
)

func FuzzNormalizeHookPayload(f *testing.F) {
	f.Add([]byte(`{"hook_event_name":"PreToolUse","session_id":"s","tool_name":"Edit","cwd":"/tmp","tool_input":{"file_path":"a.go"}}`))
	f.Add([]byte(`{"hook_event_name":"PostToolUse","session_id":"s","tool_name":"Bash","tool_input":{"command":"go test ./..."}}`))
	f.Add([]byte(`{"hook_event_name":"Stop","session_id":"s"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[`))
	f.Add([]byte(`null`))

	n := DefaultNormalizer(Options{Root: "/tmp/city"})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if !json.Valid(raw) {
			_, _, _ = n.Normalize(AgentStub, raw)
			return
		}
		_, _, _ = n.Normalize(AgentStub, raw)
		_, _, _ = n.Normalize(AgentCodex, raw)
		_, _, _ = n.Normalize(AgentAntigravity, raw)
		_, _, _ = n.Normalize(AgentCursor, raw)
		_, _, _ = n.Normalize("unknown", raw)
	})
}

func FuzzCodexApplyPatch(f *testing.F) {
	f.Add("*** Update File: a.go\n")
	f.Add("*** Add File: b.go\n+package b\n")
	f.Add("*** Delete File: c.go\n")
	f.Add("*** Update File: old.go\n*** Move to: new.go\n")
	f.Add("")
	f.Add("not a patch")
	f.Add("*** Update File:\n*** Move to:\n")
	f.Fuzz(func(t *testing.T, patch string) {
		files := ParseApplyPatch(patch)
		for _, file := range files {
			if file.Path == "" && file.MoveTo != "" {
				t.Fatalf("move target without path: %+v", file)
			}
		}
	})
}
