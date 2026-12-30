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
	Port              int      `yaml:"port"`
	ScanRoots         []string `yaml:"scanRoots"`
	SkipPersonalRoots []string `yaml:"skipPersonalRoots"`
	Host              string   `yaml:"host"`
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

// Load reads configuration from path, applying defaults then env overrides.
// A missing file is not an error — defaults are returned.
func Load(path string) (Config, error) {
	cfg := Default()
	cleaned := filepath.Clean(path)
	// #nosec G304 -- path is an explicit config file location chosen by the caller
	data, err := os.ReadFile(cleaned)
	if err != nil {
		if os.IsNotExist(err) {
			applyEnv(&cfg)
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
	applyEnv(&cfg)
	return cfg, nil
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
