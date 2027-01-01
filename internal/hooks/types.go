package hooks

import "encoding/json"

// Canonical normalized agent event types.
const (
	TypeIntent  = "agent.intent"
	TypeTesting = "agent.testing"
	TypeEdited  = "agent.edited"
	TypeIdle    = "agent.idle"
)

// KnownAgent lists agents that may be registered with the normalizer.
const (
	AgentPortable    = "portable"
	AgentClaude      = "claude"
	AgentCodex       = "codex"
	AgentAntigravity = "antigravity"
	AgentCursor      = "cursor"
	AgentCopilot     = "copilot"
	AgentKiro        = "kiro"
	AgentStub        = "stub" // infrastructure/demo adapter for DEF-285
)

// NormalizedEvent is the city-facing agent lifecycle event.
type NormalizedEvent struct {
	Type       string `json:"type"`
	SessionID  string `json:"sessionId"`
	BuildingID string `json:"buildingId,omitempty"`
	File       string `json:"file,omitempty"`
	Agent      string `json:"agent"`
	Tool       string `json:"tool,omitempty"`
	MoveTarget string `json:"moveTarget,omitempty"`
}

// RawHint is the adapter-decoded intermediate form before path/building resolution.
type RawHint struct {
	HookEvent  string // PreToolUse, PostToolUse, Stop, SessionStart, afterFileEdit, ...
	SessionID  string
	Tool       string
	File       string
	Command    string
	Cwd        string
	MoveTarget string
}

// Adapter decodes an agent-specific JSON payload into raw hints.
type Adapter interface {
	Name() string
	Decode(raw json.RawMessage) ([]RawHint, error)
}

// MoveHint notifies the watcher of an impending file move.
type MoveHint struct {
	From string
	To   string
}
