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
	HookEventName string          `json:"hook_event_name"`
	EventName     string          `json:"event_name"`
	Event         string          `json:"event"`
	SessionID     string          `json:"session_id"`
	AltSessionID  string          `json:"sessionId"`
	Cwd           string          `json:"cwd"`
	ToolName      string          `json:"tool_name"`
	Tool          string          `json:"tool"`
	ToolInput     json.RawMessage `json:"tool_input"`
	Input         json.RawMessage `json:"input"`
	FilePath      string          `json:"file_path"`
	Path          string          `json:"path"`
	Command       string          `json:"command"`
}

type portableToolInput struct {
	FilePath   string `json:"file_path"`
	Path       string `json:"path"`
	TargetPath string `json:"target_path"`
	ToPath     string `json:"to_path"`
	FromPath   string `json:"from_path"`
	Command    string `json:"command"`
	Operation  string `json:"operation"` // edit|write|delete|move
	Op         string `json:"op"`
}

// Decode parses an Agent Plugins 1.1 JSON payload into raw hints.
func (PortableAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	start := time.Now()
	var p portablePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("portable decode: %w", err)
	}

	event := firstNonEmpty(p.HookEventName, p.EventName, p.Event)
	if event == "" {
		return nil, fmt.Errorf("portable decode: missing hook event name")
	}
	session := firstNonEmpty(p.SessionID, p.AltSessionID)
	tool := firstNonEmpty(p.ToolName, p.Tool)
	cwd := p.Cwd

	ti := portableToolInput{}
	if len(p.ToolInput) > 0 {
		_ = json.Unmarshal(p.ToolInput, &ti)
	} else if len(p.Input) > 0 {
		_ = json.Unmarshal(p.Input, &ti)
	}

	file := firstNonEmpty(ti.FilePath, ti.Path, p.FilePath, p.Path, ti.FromPath)
	moveTo := firstNonEmpty(ti.TargetPath, ti.ToPath)
	cmd := firstNonEmpty(ti.Command, p.Command)

	if tool == "" {
		op := strings.ToLower(firstNonEmpty(ti.Operation, ti.Op))
		switch op {
		case "edit", "write", "delete", "move":
			tool = "file.modify"
		}
	}
	if strings.EqualFold(tool, "file.modify") || tool == "" {
		if moveTo != "" && file != "" {
			tool = "file.modify"
		}
	}

	hint := RawHint{
		HookEvent:  event,
		SessionID:  session,
		Tool:       tool,
		File:       file,
		Command:    cmd,
		Cwd:        cwd,
		MoveTarget: moveTo,
	}

	logging.L().Info("hook.portable_normalized",
		zap.String("event", "hook.portable_normalized"),
		zap.String("agent", AgentPortable),
		zap.String("session_id", session),
		zap.String("tool", tool),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return []RawHint{hint}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
