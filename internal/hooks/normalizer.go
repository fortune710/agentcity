package hooks

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/pathutil"
)

var testRunnerPattern = regexp.MustCompile(`(?i)(^|[;&|]\s*|\s)(vitest|jest|pytest|go\s+test)\b`)

// BuildingIndex resolves a repo-relative path to a building id.
type BuildingIndex interface {
	BuildingID(relPath string) (string, bool)
}

// MapIndex is an in-memory path → buildingId map.
type MapIndex map[string]string

// BuildingID implements BuildingIndex.
func (m MapIndex) BuildingID(relPath string) (string, bool) {
	if m == nil {
		return "", false
	}
	id, ok := m[filepath.ToSlash(relPath)]
	return id, ok
}

// Normalizer maps agent payloads to NormalizedEvent values.
type Normalizer struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
	root     string
	cityID   string
	index    BuildingIndex
}

// Options configures a Normalizer.
type Options struct {
	Root     string
	CityID   string
	Index    BuildingIndex
	Adapters []Adapter
}

// NewNormalizer builds a normalizer with the given adapters registered.
func NewNormalizer(opts Options) *Normalizer {
	n := &Normalizer{
		adapters: make(map[string]Adapter),
		root:     opts.Root,
		cityID:   opts.CityID,
		index:    opts.Index,
	}
	for _, a := range opts.Adapters {
		n.Register(a)
	}
	return n
}

// DefaultNormalizer registers built-in adapters (stub, portable, claude, codex, antigravity, cursor).
func DefaultNormalizer(opts Options) *Normalizer {
	builtins := []Adapter{
		StubAdapter{},
		PortableAdapter{},
		ClaudeAdapter{},
		CodexAdapter{},
		AntigravityAdapter{},
		CursorAdapter{},
	}
	opts.Adapters = append(builtins, opts.Adapters...)
	return NewNormalizer(opts)
}

// Register adds or replaces an adapter by name.
func (n *Normalizer) Register(a Adapter) {
	if a == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.adapters[strings.ToLower(a.Name())] = a
}

// HasAgent reports whether an adapter is registered for agent.
func (n *Normalizer) HasAgent(agent string) bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	_, ok := n.adapters[strings.ToLower(agent)]
	return ok
}

// SetIndex replaces the building path index.
func (n *Normalizer) SetIndex(index BuildingIndex) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.index = index
}

// SetRoot updates the city root used for path sanitization.
func (n *Normalizer) SetRoot(root string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.root = root
}

// Decode returns a payload's hints without resolving them, so that a caller can
// first pick the city they belong to.
func (n *Normalizer) Decode(agent string, raw json.RawMessage) ([]RawHint, error) {
	n.mu.RLock()
	adapter, ok := n.adapters[strings.ToLower(strings.TrimSpace(agent))]
	n.mu.RUnlock()
	if !ok {
		return nil, ErrUnknownAgent
	}
	hints, err := adapter.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMalformedPayload, err)
	}
	return hints, nil
}

// Normalize decodes and resolves a payload for the named agent.
func (n *Normalizer) Normalize(agent string, raw json.RawMessage) ([]NormalizedEvent, []MoveHint, error) {
	start := time.Now()
	agent = strings.ToLower(strings.TrimSpace(agent))
	hints, err := n.Decode(agent, raw)
	if err != nil {
		return nil, nil, err
	}
	n.mu.RLock()
	root, cityID, index := n.root, n.cityID, n.index
	n.mu.RUnlock()

	out := make([]NormalizedEvent, 0, len(hints))
	moves := make([]MoveHint, 0)
	for _, h := range hints {
		evs, mv, skip := n.resolveHint(agent, root, index, h)
		if skip {
			continue
		}
		out = append(out, evs...)
		if mv != nil {
			moves = append(moves, *mv)
		}
	}
	logging.L().Info("hook.normalized",
		zap.String("event", "hook.normalized"),
		zap.String("agent", agent),
		zap.String("city_id", cityID),
		zap.Int("event_count", len(out)),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return out, moves, nil
}

func (n *Normalizer) resolveHint(agent, root string, index BuildingIndex, h RawHint) ([]NormalizedEvent, *MoveHint, bool) {
	eventType := mapHookEvent(h)
	if eventType == "" {
		return nil, nil, true
	}

	rel, ok := sanitizePath(root, h.Cwd, h.File)
	if eventType != TypeIdle && eventType != TypeTesting && h.File != "" && !ok {
		return nil, nil, true
	}
	if eventType == TypeTesting && h.File == "" {
		rel = ""
	}

	buildingID := ""
	if rel != "" {
		buildingID = resolveBuildingID(index, rel)
	}

	ev := NormalizedEvent{
		Type:       eventType,
		SessionID:  h.SessionID,
		BuildingID: buildingID,
		File:       rel,
		Agent:      agent,
		Tool:       h.Tool,
	}

	var move *MoveHint
	if h.MoveTarget != "" {
		to, toOK := sanitizePath(root, h.Cwd, h.MoveTarget)
		if toOK {
			ev.MoveTarget = to
			if rel != "" {
				move = &MoveHint{From: rel, To: to}
			}
		}
	}

	if eventType == TypeIdle {
		ev.BuildingID = ""
		ev.File = ""
	}

	logging.L().Debug("hook.hint_resolved",
		zap.String("event", "hook.hint_resolved"),
		zap.String("agent", agent),
		zap.String("session_id", h.SessionID),
		zap.String("building_id", buildingID),
		zap.String("tool", h.Tool),
	)
	return []NormalizedEvent{ev}, move, false
}

func mapHookEvent(h RawHint) string {
	name := strings.ToLower(strings.TrimSpace(h.HookEvent))
	tool := strings.ToLower(strings.TrimSpace(h.Tool))
	switch name {
	case "stop", "sessionend", "session_end":
		return TypeIdle
	case "pretooluse", "pre_tool_use":
		if isBashTool(tool) && isTestCommand(h.Command) {
			return TypeTesting
		}
		if h.File == "" && !isEditTool(tool) {
			return ""
		}
		return TypeIntent
	case "posttooluse", "post_tool_use":
		if isBashTool(tool) && isTestCommand(h.Command) {
			return TypeTesting
		}
		if isEditTool(tool) || h.File != "" {
			return TypeEdited
		}
		return ""
	case "sessionstart", "session_start", "userpromptsubmit":
		return ""
	default:
		if isTestCommand(h.Command) {
			return TypeTesting
		}
		if h.File != "" {
			return TypeIntent
		}
		return ""
	}
}

func isBashTool(tool string) bool {
	switch tool {
	case "bash", "shell", "run_terminal_cmd", "terminal", "run_command":
		return true
	default:
		return false
	}
}

func isEditTool(tool string) bool {
	switch strings.ToLower(tool) {
	case "edit", "write", "delete", "multiedit", "create", "strreplace", "apply_patch",
		"write_to_file", "replace_file_content", "write_file", "edit_file", "file.modify":
		return true
	default:
		return false
	}
}

func isTestCommand(cmd string) bool {
	return testRunnerPattern.MatchString(cmd)
}

func sanitizePath(root, cwd, file string) (string, bool) {
	file = strings.TrimSpace(file)
	if file == "" {
		return "", false
	}
	file = filepath.Clean(file)
	abs := file
	if !filepath.IsAbs(file) {
		base := cwd
		if base == "" {
			base = root
		}
		if base == "" {
			return filepath.ToSlash(file), true
		}
		abs = filepath.Join(base, file)
	}
	abs = filepath.Clean(abs)
	if root == "" {
		return filepath.ToSlash(filepath.Base(abs)), true
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	if rel, ok := pathutil.Within(rootAbs, abs); ok {
		return rel, true
	}
	// The agent may reach the city through a symlink.
	return pathutil.Within(pathutil.Resolve(rootAbs), pathutil.Resolve(abs))
}

func resolveBuildingID(index BuildingIndex, rel string) string {
	rel = filepath.ToSlash(rel)
	if index != nil {
		if id, ok := index.BuildingID(rel); ok {
			return id
		}
	}
	return city.NewBuildingID(rel)
}

// Sentinel errors for the HTTP handler.
var (
	ErrUnknownAgent     = fmt.Errorf("unknown agent")
	ErrMalformedPayload = fmt.Errorf("malformed payload")
)
