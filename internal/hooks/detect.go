package hooks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// Detection is a coding agent found in the project or installed on this machine.
type Detection struct {
	Agent string
	dir   string
	file  string

	template []byte
}

type agentSpec struct {
	agent, dir, file string
	executables      []string
	homeDirs         []string
	template         []byte
}

func agentSpecs() []agentSpec {
	return []agentSpec{
		{AgentClaude, ".claude", "settings.json", []string{"claude"}, []string{".claude"}, ClaudeSettingsJSON},
		{AgentCodex, ".codex", "hooks.json", []string{"codex"}, []string{".codex"}, CodexHooksJSON},
		// A bare ~/.gemini also belongs to Gemini CLI, so only Antigravity's own folders count.
		{
			AgentAntigravity, ".agents", "hooks.json",
			[]string{"antigravity", "agy"},
			[]string{".gemini/config", ".gemini/antigravity", ".gemini/antigravity-cli", ".gemini/antigravity-ide"},
			AntigravityHooksJSON,
		},
		{AgentCursor, ".cursor", "hooks.json", []string{"cursor", "cursor-agent"}, []string{".cursor"}, CursorHooksJSON},
	}
}

// DetectAgents reports which coding agents should get hooks for the project at root.
func DetectAgents(root string) ([]Detection, error) {
	start := time.Now()
	home, err := os.UserHomeDir()
	if err != nil {
		// Without a home directory, project folders and PATH still identify agents.
		home = ""
	}

	var found []Detection
	agents := []string{}
	for _, spec := range agentSpecs() {
		inProject, err := usedByProject(root, spec)
		if err != nil {
			return nil, err
		}
		if !inProject && !installed(home, spec) {
			continue
		}
		found = append(found, Detection{Agent: spec.agent, dir: spec.dir, file: spec.file, template: spec.template})
		agents = append(agents, spec.agent)
	}

	logging.L().Info("hooks.detected",
		zap.String("event", "hooks.detected"),
		zap.Strings("agents", agents),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return found, nil
}

func usedByProject(root string, spec agentSpec) (bool, error) {
	dir := filepath.Join(root, spec.dir)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check %s: %w", dir, err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("%s is not a directory", dir)
	}
	// .agents is shared by several tools, so it only counts once it holds a hooks file.
	if spec.agent != AgentAntigravity {
		return true, nil
	}
	_, err = os.Lstat(filepath.Join(dir, spec.file))
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("check %s: %w", dir, err)
	}
	return err == nil, nil
}

func installed(home string, spec agentSpec) bool {
	for _, name := range spec.executables {
		if _, err := exec.LookPath(name); err == nil {
			return true
		}
	}
	if home == "" {
		return false
	}
	for _, dir := range spec.homeDirs {
		if info, err := os.Stat(filepath.Join(home, filepath.FromSlash(dir))); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}
