package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// CodexAdapter decodes Codex apply_patch / Edit|Write hook payloads.
type CodexAdapter struct{}

// Name returns the codex agent id.
func (CodexAdapter) Name() string { return AgentCodex }

type codexPayload struct {
	HookEventName string `json:"hook_event_name"`
	SessionID     string `json:"session_id"`
	Cwd           string `json:"cwd"`
	ToolName      string `json:"tool_name"`
	ToolInput     struct {
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
		Patch    string `json:"patch"`
		Input    string `json:"input"`
	} `json:"tool_input"`
}

// Decode parses Codex payloads, expanding apply_patch into per-file hints.
func (CodexAdapter) Decode(raw json.RawMessage) ([]RawHint, error) {
	start := time.Now()
	var p codexPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("codex decode: %w", err)
	}
	if strings.TrimSpace(p.HookEventName) == "" {
		return nil, fmt.Errorf("codex decode: missing hook_event_name")
	}
	patch := firstNonEmpty(p.ToolInput.Patch, p.ToolInput.Input)
	if strings.EqualFold(p.ToolName, "apply_patch") {
		patch = firstNonEmpty(p.ToolInput.Command, patch)
	}
	files := ParseApplyPatch(patch)
	if len(files) == 0 && p.ToolInput.FilePath != "" {
		files = []patchFile{{Path: p.ToolInput.FilePath}}
	}
	out := make([]RawHint, 0, 1)
	if len(files) == 0 {
		out = append(out, RawHint{
			HookEvent: p.HookEventName,
			SessionID: p.SessionID,
			Tool:      p.ToolName,
			Command:   p.ToolInput.Command,
			Cwd:       p.Cwd,
		})
	} else {
		for _, f := range files {
			out = append(out, RawHint{
				HookEvent:  p.HookEventName,
				SessionID:  p.SessionID,
				Tool:       firstNonEmpty(p.ToolName, "apply_patch"),
				File:       f.Path,
				Cwd:        p.Cwd,
				MoveTarget: f.MoveTo,
			})
		}
	}
	logging.L().Info("hook.codex_patch_parsed",
		zap.String("event", "hook.codex_patch_parsed"),
		zap.String("agent", AgentCodex),
		zap.String("session_id", p.SessionID),
		zap.Int("file_count", len(files)),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return out, nil
}

type patchFile struct {
	Path   string
	MoveTo string
}

// ParseApplyPatch extracts file paths from a Codex apply_patch string.
func ParseApplyPatch(patch string) []patchFile {
	if strings.TrimSpace(patch) == "" {
		return nil
	}
	var out []patchFile
	var pendingUpdate string
	flushUpdate := func() {
		if pendingUpdate != "" {
			out = append(out, patchFile{Path: pendingUpdate})
			pendingUpdate = ""
		}
	}
	for _, line := range strings.Split(patch, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "*** Update File:"):
			flushUpdate()
			pendingUpdate = strings.TrimSpace(strings.TrimPrefix(line, "*** Update File:"))
		case strings.HasPrefix(line, "*** Add File:"):
			flushUpdate()
			path := strings.TrimSpace(strings.TrimPrefix(line, "*** Add File:"))
			if path != "" {
				out = append(out, patchFile{Path: path})
			}
		case strings.HasPrefix(line, "*** Delete File:"):
			flushUpdate()
			path := strings.TrimSpace(strings.TrimPrefix(line, "*** Delete File:"))
			if path != "" {
				out = append(out, patchFile{Path: path})
			}
		case strings.HasPrefix(line, "*** Move to:"):
			to := strings.TrimSpace(strings.TrimPrefix(line, "*** Move to:"))
			if pendingUpdate != "" && to != "" {
				out = append(out, patchFile{Path: pendingUpdate, MoveTo: to})
				pendingUpdate = ""
			} else if to != "" {
				out = append(out, patchFile{Path: to})
			}
		}
	}
	flushUpdate()
	return out
}
