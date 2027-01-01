package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// AntigravityAdapter decodes Google Antigravity hook payloads.
type AntigravityAdapter struct{}

// Name returns the antigravity agent id.
func (AntigravityAdapter) Name() string { return AgentAntigravity }

type antigravityPayload struct {
	HookEventName  string `json:"hook_event_name"`
	NativeEvent    string `json:"hookEventName"`
	ConversationID string `json:"conversationId"`
	ToolCall       struct {
		Name string `json:"name"`
		Args struct {
			Path        string `json:"Path"`
			TargetFile  string `json:"TargetFile"`
			FilePath    string `json:"file_path"`
			Command     string `json:"command"`
			CommandLine string `json:"CommandLine"`
		} `json:"args"`
	} `json:"toolCall"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		TargetFile string `json:"TargetFile"`
		FilePath   string `json:"file_path"`
		Command    string `json:"command"`
	} `json:"tool_input"`
}

// Decode parses Antigravity write_to_file / replace_file_content payloads.
func (AntigravityAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	start := time.Now()
	var p antigravityPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("antigravity decode: %w", err)
	}
	event := firstNonEmpty(p.NativeEvent, p.HookEventName)
	session := firstNonEmpty(p.ConversationID, p.SessionID)
	tool := firstNonEmpty(p.ToolCall.Name, p.ToolName)
	if strings.TrimSpace(event) == "" {
		return nil, fmt.Errorf("antigravity decode: missing hook_event_name")
	}
	file := firstNonEmpty(p.ToolCall.Args.Path, p.ToolCall.Args.TargetFile, p.ToolCall.Args.FilePath, p.ToolInput.TargetFile, p.ToolInput.FilePath)
	hint := RawHint{
		HookEvent: event,
		SessionID: session,
		Tool:      tool,
		File:      file,
		Command:   firstNonEmpty(p.ToolCall.Args.CommandLine, p.ToolCall.Args.Command, p.ToolInput.Command),
		Cwd:       p.Cwd,
	}
	logging.L().Info("hook.antigravity_normalized",
		zap.String("event", "hook.antigravity_normalized"),
		zap.String("agent", AgentAntigravity),
		zap.String("session_id", session),
		zap.String("tool", tool),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return []RawHint{hint}, nil
}
