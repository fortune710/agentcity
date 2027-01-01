package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
)

// StubAdapter decodes a minimal Claude-like payload used by DEF-285 infrastructure tests
// and demos until dedicated agent adapters land in DEF-286+.
type StubAdapter struct{}

// Name returns the stub agent id.
func (StubAdapter) Name() string { return AgentStub }

type stubPayload struct {
	HookEventName string `json:"hook_event_name"`
	SessionID     string `json:"session_id"`
	ToolName      string `json:"tool_name"`
	Cwd           string `json:"cwd"`
	ToolInput     struct {
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
		Target   string `json:"target_path"`
	} `json:"tool_input"`
}

// Decode parses stub JSON into raw hints.
func (StubAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	var p stubPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("stub decode: %w", err)
	}
	event := strings.TrimSpace(p.HookEventName)
	if event == "" {
		return nil, fmt.Errorf("stub decode: missing hook_event_name")
	}
	return []RawHint{{
		HookEvent:  event,
		SessionID:  p.SessionID,
		Tool:       p.ToolName,
		File:       p.ToolInput.FilePath,
		Command:    p.ToolInput.Command,
		Cwd:        p.Cwd,
		MoveTarget: p.ToolInput.Target,
	}}, nil
}
