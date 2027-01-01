package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// ClaudeAdapter decodes Claude Code native HTTP hook payloads.
type ClaudeAdapter struct{}

// Name returns the claude agent id.
func (ClaudeAdapter) Name() string { return AgentClaude }

type claudePayload struct {
	HookEventName string `json:"hook_event_name"`
	SessionID     string `json:"session_id"`
	Cwd           string `json:"cwd"`
	ToolName      string `json:"tool_name"`
	ToolInput     struct {
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
	} `json:"tool_input"`
}

// Decode parses Claude Code JSON into raw hints.
func (ClaudeAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	start := time.Now()
	var p claudePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("claude decode: %w", err)
	}
	if strings.TrimSpace(p.HookEventName) == "" {
		return nil, fmt.Errorf("claude decode: missing hook_event_name")
	}
	hint := RawHint{
		HookEvent: p.HookEventName,
		SessionID: p.SessionID,
		Tool:      p.ToolName,
		File:      p.ToolInput.FilePath,
		Command:   p.ToolInput.Command,
		Cwd:       p.Cwd,
	}
	logging.L().Info("hook.claude_normalized",
		zap.String("event", "hook.claude_normalized"),
		zap.String("agent", AgentClaude),
		zap.String("session_id", p.SessionID),
		zap.String("tool", p.ToolName),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return []RawHint{hint}, nil
}

// MergeClaudeSettings merges AgentCity HTTP hooks into an existing settings object
// without clobbering unrelated keys. Used by DEF-289 init --hooks.
func MergeClaudeSettings(existing []byte) ([]byte, error) {
	var base map[string]any
	if len(existing) == 0 {
		base = map[string]any{}
	} else if err := json.Unmarshal(existing, &base); err != nil {
		return nil, fmt.Errorf("parse existing claude settings: %w", err)
	}
	var patch map[string]any
	if err := json.Unmarshal(ClaudeSettingsJSON, &patch); err != nil {
		return nil, fmt.Errorf("parse claude template: %w", err)
	}
	baseHooks, _ := base["hooks"].(map[string]any)
	if baseHooks == nil {
		baseHooks = map[string]any{}
	}
	patchHooks, _ := patch["hooks"].(map[string]any)
	for event, entries := range patchHooks {
		list, _ := baseHooks[event].([]any)
		incoming, _ := entries.([]any)
		for _, item := range incoming {
			if !claudeHookPresent(list, item) {
				list = append(list, item)
			}
		}
		baseHooks[event] = list
	}
	base["hooks"] = baseHooks
	return json.MarshalIndent(base, "", "  ")
}

func claudeHookPresent(list []any, item any) bool {
	want, _ := json.Marshal(item)
	for _, existing := range list {
		got, _ := json.Marshal(existing)
		if string(got) == string(want) {
			return true
		}
	}
	return false
}
