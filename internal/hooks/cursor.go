package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// CursorAdapter decodes Grok Build / Cursor version:1 hook payloads.
type CursorAdapter struct{}

// Name returns the cursor agent id.
func (CursorAdapter) Name() string { return AgentCursor }

type cursorPayload struct {
	Version        int    `json:"version"`
	HookEventName  string `json:"hook_event_name"`
	Event          string `json:"event"`
	SessionID      string `json:"session_id"`
	ConversationID string `json:"conversation_id"`
	Cwd            string `json:"cwd"`
	ToolName       string `json:"tool_name"`
	FilePath       string `json:"file_path"`
	ToolInput      struct {
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
	} `json:"tool_input"`
}

// Decode parses preToolUse / afterFileEdit Cursor payloads.
func (CursorAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	start := time.Now()
	var p cursorPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("cursor decode: %w", err)
	}
	event := firstNonEmpty(p.HookEventName, p.Event)
	if event == "" {
		return nil, fmt.Errorf("cursor decode: missing hook event")
	}
	// Normalize Cursor event names into the shared mapper vocabulary.
	switch strings.ToLower(event) {
	case "pretooluse":
		event = "PreToolUse"
	case "afterfileedit", "posttooluse":
		event = "PostToolUse"
	case "stop":
		event = "Stop"
	}
	file := firstNonEmpty(p.FilePath, p.ToolInput.FilePath)
	session := firstNonEmpty(p.SessionID, p.ConversationID)
	hint := RawHint{
		HookEvent: event,
		SessionID: session,
		Tool:      p.ToolName,
		File:      file,
		Command:   p.ToolInput.Command,
		Cwd:       p.Cwd,
	}
	logging.L().Info("hook.cursor_normalized",
		zap.String("event", "hook.cursor_normalized"),
		zap.String("agent", AgentCursor),
		zap.String("session_id", session),
		zap.String("tool", p.ToolName),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return []RawHint{hint}, nil
}
