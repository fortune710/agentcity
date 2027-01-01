package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// PortableAdapter decodes Agent Plugins 1.1 payloads (file.modify profile).
type PortableAdapter struct{}

// Name returns the portable agent id.
func (PortableAdapter) Name() string { return AgentPortable }

type portablePayload struct {
	HookEventName string           `json:"hook_event_name"`
	SessionID     string           `json:"session_id"`
	Cwd           string           `json:"cwd"`
	ToolName      string           `json:"tool_name"`
	ToolInput     json.RawMessage  `json:"tool_input"`
	ToolProfile   *portableProfile `json:"tool_profile"`
}

// portableProfile is the only part of a tool call the spec gives portable meaning to.
type portableProfile struct {
	Name  string `json:"name"`
	Input struct {
		Command    string `json:"command"`
		Operations []struct {
			Kind string `json:"kind"`
			Path string `json:"path"`
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"operations"`
	} `json:"input"`
}

type portableToolInput struct {
	FilePath string `json:"file_path"`
	Path     string `json:"path"`
	Command  string `json:"command"`
}

// Decode parses an Agent Plugins 1.1 JSON payload into raw hints.
func (PortableAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	start := time.Now()
	var p portablePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("portable decode: %w", err)
	}
	if p.HookEventName == "" {
		return nil, fmt.Errorf("portable decode: missing hook_event_name")
	}
	hints := p.hints()

	logging.L().Info("hook.portable_normalized",
		zap.String("event", "hook.portable_normalized"),
		zap.String("agent", AgentPortable),
		zap.String("session_id", p.SessionID),
		zap.String("tool", p.ToolName),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return hints, nil
}

// hints filters tool events here because portable hooks have no matchers:
// the client invokes the handler for every tool call, reads included.
func (p portablePayload) hints() []RawHint {
	base := RawHint{HookEvent: p.HookEventName, SessionID: p.SessionID, Cwd: p.Cwd, Tool: p.ToolName}
	if p.HookEventName != "PreToolUse" && p.HookEventName != "PostToolUse" {
		return []RawHint{base}
	}

	if profile := p.ToolProfile; profile != nil {
		switch profile.Name {
		case "shell":
			base.Tool, base.Command = "shell", profile.Input.Command
			return []RawHint{base}
		case "file.modify":
			out := make([]RawHint, 0, len(profile.Input.Operations))
			for _, op := range profile.Input.Operations {
				hint := base
				hint.Tool, hint.File, hint.MoveTarget = "file.modify", firstNonEmpty(op.Path, op.From), op.To
				out = append(out, hint)
			}
			return out
		default:
			return nil
		}
	}

	var in portableToolInput
	// tool_input is client-native and may not be an object; a mismatch just leaves the fields empty.
	_ = json.Unmarshal(p.ToolInput, &in)
	switch tool := strings.ToLower(p.ToolName); {
	case isEditTool(tool):
		base.File = firstNonEmpty(in.FilePath, in.Path)
	case isBashTool(tool):
		base.Command = in.Command
	default:
		return nil
	}
	return []RawHint{base}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
