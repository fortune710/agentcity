package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Config holds user preferences for the AgentCity CLI.
type Config struct {
	Port              int             `yaml:"port"`
	ScanRoots         []string        `yaml:"scanRoots"`
	SkipPersonalRoots []string        `yaml:"skipPersonalRoots"`
	Host              string          `yaml:"host"`
	Telemetry         TelemetryConfig `yaml:"telemetry"`
	Visual            VisualConfig    `yaml:"visual,omitempty"`
	Server            string          `yaml:"server,omitempty"` // the sync server last signed in to
}

// VisualConfig holds optional defaults for the city's local look.
type VisualConfig struct {
	Weather        string `yaml:"weather,omitempty"`
	TimeOfDay      string `yaml:"timeOfDay,omitempty"`
	ReducedEffects string `yaml:"reducedEffects,omitempty"`
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Port: 4747,
		Host: "127.0.0.1",
		SkipPersonalRoots: []string{
			"Documents",
			"Downloads",
			"Desktop",
			"Library",
		},
		Telemetry: DefaultTelemetry(),
	}
}

// DefaultPath returns ~/.config/agentcity/config.yaml.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".config", "agentcity", "config.yaml"), nil
}

// Load reads the config file at path and applies the environment's overrides.
func Load(path string) (Config, error) {
	cfg, err := LoadFile(path)
	if err != nil {
		return Config{}, err
	}
	applyEnv(&cfg)
	return cfg, nil
}

// LoadFile reads the config file alone. Use it to change the file: saving what
// Load returns would keep an override meant for one run.
func LoadFile(path string) (Config, error) {
	cfg := Default()
	cleaned := filepath.Clean(path)
	// #nosec G304 -- path is an explicit config file location chosen by the caller
	data, err := os.ReadFile(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Port == 0 {
		cfg.Port = 4747
	}
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	if len(cfg.SkipPersonalRoots) == 0 {
		cfg.SkipPersonalRoots = Default().SkipPersonalRoots
	}
	if cfg.Telemetry.Host == "" {
		cfg.Telemetry.Host = DefaultPostHogHost
	}
	return cfg, nil
}

// Save writes configuration to path, creating parent directories as needed.
func Save(path string, cfg Config) error {
	cleaned := filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(cleaned), 0o750); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if cfg.Telemetry.Host == "" {
		cfg.Telemetry.Host = DefaultPostHogHost
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(cleaned, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("AGENTCITY_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			cfg.Port = p
		}
	}
	if v := os.Getenv("AGENTCITY_HOST"); v != "" {
		cfg.Host = v
	}
}
