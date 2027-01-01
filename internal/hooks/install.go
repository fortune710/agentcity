package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
)

type pendingConfig struct {
	dir, path string
	contents  []byte
	mode      os.FileMode
	original  []byte
	existed   bool
}

type projectHookConfig struct {
	dir, file, executable string
	template              []byte
}

// InstallProjectHooks installs hooks for agents configured in the project or on PATH.
// Existing settings and unrelated hook entries are preserved.
func InstallProjectHooks(root string) error {
	pending, err := planProjectHooks(root)
	if err != nil {
		return err
	}
	for _, item := range pending {
		if err := writeProjectHookConfig(item); err != nil {
			return err
		}
	}
	return nil
}

// ValidateProjectHooks checks detected configurations before city initialization.
func ValidateProjectHooks(root string) error {
	_, err := planProjectHooks(root)
	return err
}

func planProjectHooks(root string) ([]pendingConfig, error) {
	configs := []projectHookConfig{
		{".claude", "settings.json", "claude", ClaudeSettingsJSON},
		{".codex", "hooks.json", "codex", CodexHooksJSON},
		{".agents", "hooks.json", "antigravity", AntigravityHooksJSON},
		{".cursor", "hooks.json", "cursor", CursorHooksJSON},
	}
	var pending []pendingConfig
	for _, cfg := range configs {
		dir := filepath.Join(root, cfg.dir)
		info, err := os.Lstat(dir)
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("check %s: %w", dir, err)
		}
		if err == nil && !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", dir)
		}
		detected := err == nil && cfg.dir != ".agents"
		if cfg.dir == ".agents" && err == nil {
			if _, configErr := os.Lstat(filepath.Join(dir, cfg.file)); configErr == nil {
				detected = true
			} else if !os.IsNotExist(configErr) {
				return nil, fmt.Errorf("check %s: %w", dir, configErr)
			}
		}
		if !detected {
			if _, err := exec.LookPath(cfg.executable); err != nil {
				continue
			}
		}
		path := filepath.Join(dir, cfg.file)
		fileInfo, statErr := os.Lstat(path)
		if statErr != nil && !os.IsNotExist(statErr) {
			return nil, fmt.Errorf("stat %s: %w", path, statErr)
		}
		if statErr == nil && !fileInfo.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", path)
		}
		// #nosec G304 -- path is a fixed agent config beneath the user's selected project.
		existing, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if statErr == nil && len(existing) == 0 {
			return nil, fmt.Errorf("%s is empty", path)
		}
		merged, err := mergeProjectHooks(existing, cfg.template)
		if err != nil {
			return nil, fmt.Errorf("merge %s: %w", path, err)
		}
		mode := os.FileMode(0o600)
		if statErr == nil {
			mode = fileInfo.Mode().Perm()
		}
		pending = append(pending, pendingConfig{dir, path, merged, mode, existing, statErr == nil})
	}
	return pending, nil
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
