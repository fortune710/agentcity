package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

type pendingConfig struct {
	dir, path string
	contents  []byte
	mode      os.FileMode
	original  []byte
	existed   bool
	result    Installed
}

// Install outcomes reported per config file.
const (
	StatusCreated   = "created"
	StatusUpdated   = "updated"
	StatusUnchanged = "unchanged"
)

// Installed describes one hook file handled by InstallProjectHooks.
type Installed struct {
	Agent  string
	Path   string // slash-separated, relative to the project root
	Status string
}

// portablePackageDir holds the Agent Plugins package that users of Copilot, Kiro
// and other clients without a native fallback add through their plugin manager.
const portablePackageDir = ".agentcity/agent-plugin"

// InstallProjectHooks writes hook configs for every detected agent, plus the
// portable plugin package. Existing settings and unrelated hook entries are preserved.
func InstallProjectHooks(root string) ([]Installed, error) {
	start := time.Now()
	pending, err := planProjectHooks(root)
	if err != nil {
		return nil, err
	}
	results := make([]Installed, 0, len(pending))
	agents := []string{}
	for _, item := range pending {
		if item.result.Status != StatusUnchanged {
			if err := writeProjectHookConfig(item); err != nil {
				return nil, err
			}
		}
		results = append(results, item.result)
		if !slices.Contains(agents, item.result.Agent) {
			agents = append(agents, item.result.Agent)
		}
	}
	logging.L().Info("hooks.installed",
		zap.String("event", "hooks.installed"),
		zap.Strings("agents", agents),
		zap.Int("file_count", len(results)),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return results, nil
}

// Wiring is the state of one detected agent's project hook config.
type Wiring struct {
	Agent string
	Path  string // slash-separated, relative to the project root
	Wired bool
	Err   error // set when the existing config cannot be read or merged
}

// CheckProjectHooks reports, without writing, whether each detected agent has AgentCity's hooks.
func CheckProjectHooks(root string) ([]Wiring, error) {
	detected, err := DetectAgents(root)
	if err != nil {
		return nil, err
	}
	out := make([]Wiring, 0, len(detected))
	for _, agent := range detected {
		rel := path.Join(agent.dir, agent.file)
		item, err := planConfig(root, agent.Agent, rel, agent.template)
		out = append(out, Wiring{
			Agent: agent.Agent, Path: rel,
			Wired: err == nil && item.result.Status == StatusUnchanged, Err: err,
		})
	}
	return out, nil
}

// ValidateProjectHooks checks detected configurations before city initialization.
func ValidateProjectHooks(root string) error {
	_, err := planProjectHooks(root)
	return err
}

func planProjectHooks(root string) ([]pendingConfig, error) {
	detected, err := DetectAgents(root)
	if err != nil {
		return nil, err
	}
	var pending []pendingConfig
	for _, agent := range detected {
		item, err := planConfig(root, agent.Agent, path.Join(agent.dir, agent.file), agent.template)
		if err != nil {
			return nil, err
		}
		pending = append(pending, item)
	}
	for _, file := range []struct {
		name     string
		contents []byte
	}{{"plugin.json", AgentPluginManifestJSON}, {"hooks.json", AgentPluginHooksJSON}} {
		item, err := planConfig(root, AgentPortable, path.Join(portablePackageDir, file.name), file.contents)
		if err != nil {
			return nil, err
		}
		pending = append(pending, item)
	}
	return pending, nil
}

// planConfig computes the new content of one config. Agent configs are merged;
// the portable package is AgentCity's own, so it is replaced.
func planConfig(root, agent, rel string, template []byte) (pendingConfig, error) {
	file := filepath.Join(root, filepath.FromSlash(rel))
	dir := filepath.Dir(file)
	fileInfo, statErr := os.Lstat(file)
	if statErr != nil && !os.IsNotExist(statErr) {
		return pendingConfig{}, fmt.Errorf("stat %s: %w", file, statErr)
	}
	if statErr == nil && !fileInfo.Mode().IsRegular() {
		return pendingConfig{}, fmt.Errorf("%s is not a regular file", file)
	}
	// #nosec G304 -- path is a fixed agent config beneath the user's selected project.
	existing, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return pendingConfig{}, fmt.Errorf("read %s: %w", file, err)
	}
	if statErr == nil && len(existing) == 0 {
		return pendingConfig{}, fmt.Errorf("%s is empty", file)
	}
	contents := bytes.TrimSpace(template)
	if agent != AgentPortable {
		contents, err = mergeProjectHooks(existing, template)
		if err != nil {
			return pendingConfig{}, fmt.Errorf("merge %s: %w", file, err)
		}
	}
	item := pendingConfig{
		dir: dir, path: file, contents: contents, mode: 0o600,
		original: existing, existed: statErr == nil,
		result: Installed{Agent: agent, Path: rel, Status: StatusCreated},
	}
	if statErr == nil {
		item.mode = fileInfo.Mode().Perm()
		item.result.Status = StatusUpdated
		if sameJSON(existing, contents) {
			item.result.Status = StatusUnchanged
		}
	}
	return item, nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func writeProjectHookConfig(item pendingConfig) error {
	dir, path, merged, mode := item.dir, item.path, item.contents, item.mode
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := checkConfigUnchanged(item); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".agentcity-hooks-*")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set config permissions: %w", err)
	}
	if _, err := tmp.Write(append(merged, '\n')); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close config: %w", err)
	}
	if err := checkConfigUnchanged(item); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func checkConfigUnchanged(item pendingConfig) error {
	dirInfo, err := os.Lstat(item.dir)
	if err != nil || !dirInfo.IsDir() {
		return fmt.Errorf("config directory changed: %s", item.dir)
	}
	info, err := os.Lstat(item.path)
	if os.IsNotExist(err) && !item.existed {
		return nil
	}
	if err != nil || !item.existed || !info.Mode().IsRegular() || info.Mode().Perm() != item.mode {
		return fmt.Errorf("config changed since validation: %s", item.path)
	}
	// #nosec G304 -- path is a fixed agent config beneath the user's selected project.
	current, err := os.ReadFile(item.path)
	if err != nil || !bytes.Equal(current, item.original) {
		return fmt.Errorf("config changed since validation: %s", item.path)
	}
	return nil
}

func mergeProjectHooks(existing, template []byte) ([]byte, error) {
	base := map[string]any{}
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &base); err != nil {
			return nil, err
		}
		if base == nil {
			return nil, fmt.Errorf("expected JSON object")
		}
	}
	var patch map[string]any
	if err := json.Unmarshal(template, &patch); err != nil {
		return nil, err
	}
	if v, ok := patch["version"]; ok {
		if existingVersion, exists := base["version"]; exists && !reflect.DeepEqual(existingVersion, v) {
			return nil, fmt.Errorf("unsupported config version")
		}
		base["version"] = v
	}
	current := map[string]any{}
	if value, ok := base["hooks"]; ok {
		var valid bool
		current, valid = value.(map[string]any)
		if !valid {
			return nil, fmt.Errorf("hooks must be an object")
		}
	}
	for event, value := range patch["hooks"].(map[string]any) {
		var list []any
		if old, ok := current[event]; ok {
			var valid bool
			list, valid = old.([]any)
			if !valid {
				return nil, fmt.Errorf("hooks.%s must be an array", event)
			}
		}
		for _, item := range value.([]any) {
			if !claudeHookPresent(list, item) {
				list = append(list, item)
			}
		}
		current[event] = list
	}
	base["hooks"] = current
	return json.MarshalIndent(base, "", "  ")
}
