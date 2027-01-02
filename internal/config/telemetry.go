package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
)

// DefaultPostHogHost is the default PostHog ingest host for CLI telemetry.
const DefaultPostHogHost = "https://us.i.posthog.com"

// TelemetryConfig stores opt-in consent and a pseudonymous install identity.
type TelemetryConfig struct {
	Enabled   bool   `yaml:"enabled"`
	Prompted  bool   `yaml:"prompted"`
	InstallID string `yaml:"installId"`
	Host      string `yaml:"host"`
}

// PromptEnv describes whether a consent prompt is allowed.
type PromptEnv struct {
	TTY      bool
	CI       bool
	Prompted bool
	Command  string
}

// ResolveOpts carries runtime overrides for telemetry shipping.
type ResolveOpts struct {
	Env  string
	Flag string
	TTY  bool
	CI   bool
}

// DefaultTelemetry returns disabled, unprompted telemetry defaults.
func DefaultTelemetry() TelemetryConfig {
	return TelemetryConfig{
		Enabled:  false,
		Prompted: false,
		Host:     DefaultPostHogHost,
	}
}

// DetectCI reports common CI environment markers.
func DetectCI() bool {
	if truthy(os.Getenv("CI")) || truthy(os.Getenv("GITHUB_ACTIONS")) {
		return true
	}
	return false
}

// TelemetryEnv returns AGENTCITY_TELEMETRY (on|off) when set.
func TelemetryEnv() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("AGENTCITY_TELEMETRY")))
}

// PostHogHost returns AGENTCITY_POSTHOG_HOST when set, else the saved host.
// The override is never written back to config.yaml.
func PostHogHost(cfg Config) string {
	if v := strings.TrimSpace(os.Getenv("AGENTCITY_POSTHOG_HOST")); v != "" {
		return v
	}
	return cfg.Telemetry.Host
}

// ShouldPrompt reports whether the first-run consent prompt should run.
func ShouldPrompt(cfg Config, env PromptEnv) bool {
	if env.Command == "hook" {
		return false
	}
	if cfg.Telemetry.Prompted || env.Prompted {
		return false
	}
	if env.CI || !env.TTY {
		return false
	}
	return true
}

// ResolveEnabled applies flag, env, saved consent, and CI/non-TTY defaults.
// Flag wins over env. Env wins over saved config. Unprompted CI/non-TTY stays off.
func ResolveEnabled(cfg Config, opts ResolveOpts) bool {
	if v, ok := parseOnOff(opts.Flag); ok {
		return v
	}
	if v, ok := parseOnOff(opts.Env); ok {
		return v
	}
	if cfg.Telemetry.Prompted {
		return cfg.Telemetry.Enabled
	}
	if opts.CI || !opts.TTY {
		return false
	}
	return cfg.Telemetry.Enabled
}

// EnsureInstallID assigns a pseudonymous UUID when one is not already stored.
func EnsureInstallID(cfg *Config) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if cfg.Telemetry.InstallID != "" {
		return nil
	}
	cfg.Telemetry.InstallID = uuid.NewString()
	return nil
}

func parseOnOff(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "true", "1", "yes":
		return true, true
	case "off", "false", "0", "no":
		return false, true
	default:
		return false, false
	}
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
