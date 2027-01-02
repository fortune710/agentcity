package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

const consentExplanation = `AgentCity can send optional telemetry to help improve the CLI.
Collected fields: CLI version, OS, architecture, command names, timings, and a pseudonymous install ID.
Never source code or file contents.
Enable telemetry? [Y/n] `

var (
	consentIn  io.Reader
	consentTTY *bool
	consentCI  *bool
)

func forceInteractiveConsent(in io.Reader, tty, ci bool) {
	consentIn = in
	consentTTY = &tty
	consentCI = &ci
}

func resetConsentHooks() {
	consentIn = nil
	consentTTY = nil
	consentCI = nil
	telemetryFlag = ""
}

// consentRecheck is how long a long-running command goes on an old answer.
var consentRecheck = 10 * time.Second

// stillConsented reads the saved answer again while a command runs, so that
// `telemetry off` reaches a running process without restarting it.
func stillConsented(flag string, tty, ci bool) func() bool {
	var mu sync.Mutex
	var checked time.Time
	var allowed bool
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		if !checked.IsZero() && time.Since(checked) < consentRecheck {
			return allowed
		}
		checked, allowed = time.Now(), false
		path, err := config.DefaultPath()
		if err != nil {
			return false
		}
		if cfg, err := config.Load(path); err == nil {
			allowed = config.ResolveEnabled(cfg, config.ResolveOpts{Env: config.TelemetryEnv(), Flag: flag, TTY: tty, CI: ci})
		}
		return allowed
	}
}

// runningFlag is the --telemetry value this run was given.
func runningFlag() string { return strings.ToLower(strings.TrimSpace(telemetryFlag)) }

// optedOut reports whether this run was told not to send telemetry.
func optedOut() bool {
	always := config.Config{Telemetry: config.TelemetryConfig{Enabled: true, Prompted: true}}
	return !config.ResolveEnabled(always, config.ResolveOpts{Env: config.TelemetryEnv(), Flag: runningFlag()})
}

type consentState struct {
	cfg         config.Config
	enabled     bool
	source      string
	promptedNow bool
	tty, ci     bool
}

func prepareConsent(cmd *cobra.Command) (consentState, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return consentState{}, err
	}
	cfg, err := config.LoadFile(path) // it may be saved again below
	if err != nil {
		return consentState{}, err
	}
	if err := config.EnsureInstallID(&cfg); err != nil {
		return consentState{}, err
	}

	tty := terminal()
	if cmd != nil && cmd.Annotations[noPrompt] != "" {
		tty = false
	}
	ci := inCI()

	state := consentState{cfg: cfg, source: "first_run", tty: tty, ci: ci}
	command := ""
	if cmd != nil {
		command = cmd.Name()
	}
	if config.ShouldPrompt(cfg, config.PromptEnv{TTY: tty, CI: ci, Command: command}) {
		enabled, err := promptConsent(cmd)
		if err != nil {
			return consentState{}, err
		}
		cfg.Telemetry.Enabled = enabled
		cfg.Telemetry.Prompted = true
		if err := config.Save(path, cfg); err != nil {
			return consentState{}, err
		}
		state.cfg = cfg
		state.promptedNow = true
		state.source = "first_run"
	} else if err := persistInstallID(path, &cfg); err != nil {
		return consentState{}, err
	}

	flag := strings.ToLower(strings.TrimSpace(telemetryFlag))
	if flag != "" && flag != "on" && flag != "off" {
		return consentState{}, fmt.Errorf("--telemetry must be on or off")
	}
	env := config.TelemetryEnv()
	state.enabled = config.ResolveEnabled(cfg, config.ResolveOpts{
		Env:  env,
		Flag: flag,
		TTY:  tty,
		CI:   ci,
	})
	if env != "" {
		state.source = "env"
	}
	if flag != "" {
		state.source = "cli_command"
	}
	state.cfg = cfg
	return state, nil
}

func persistInstallID(path string, cfg *config.Config) error {
	existing, err := config.LoadFile(path)
	if err != nil {
		return err
	}
	if existing.Telemetry.InstallID != "" {
		cfg.Telemetry.InstallID = existing.Telemetry.InstallID
		return nil
	}
	existing.Telemetry.InstallID = cfg.Telemetry.InstallID
	if existing.Telemetry.Host == "" {
		existing.Telemetry.Host = cfg.Telemetry.Host
	}
	return config.Save(path, existing)
}

func promptConsent(cmd *cobra.Command) (bool, error) {
	out := io.Writer(os.Stderr)
	if cmd != nil {
		out = cmd.ErrOrStderr()
	}
	if _, err := fmt.Fprint(out, consentExplanation); err != nil {
		return false, err
	}
	in := io.Reader(os.Stdin)
	if consentIn != nil {
		in = consentIn
	} else if cmd != nil && cmd.InOrStdin() != nil {
		in = cmd.InOrStdin()
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return false, fmt.Errorf("read telemetry consent: %w", err)
	}
	if err == io.EOF && strings.TrimSpace(line) == "" {
		return false, nil
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	switch answer {
	case "", "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}

// terminal reports whether a person can answer on standard input.
func terminal() bool {
	if consentTTY != nil {
		return *consentTTY
	}
	return stdinIsTTY()
}

func inCI() bool {
	if consentCI != nil {
		return *consentCI
	}
	return config.DetectCI()
}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func logConsent(state consentState) {
	logger := logging.L().With(
		zap.String("user_id", state.cfg.Telemetry.InstallID),
		zap.String("cli_version", version),
	)
	if state.promptedNow {
		logger.Info("telemetry.consent_prompted",
			zap.String("event", "telemetry.consent_prompted"),
			zap.String("source", "first_run"),
			zap.Bool("enabled", state.cfg.Telemetry.Enabled),
		)
		logger.Info("telemetry.consent_updated",
			zap.String("event", "telemetry.consent_updated"),
			zap.String("source", "first_run"),
			zap.Bool("enabled", state.cfg.Telemetry.Enabled),
		)
		return
	}
	if state.source == "env" {
		logger.Info("telemetry.consent_updated",
			zap.String("event", "telemetry.consent_updated"),
			zap.String("source", "env"),
			zap.Bool("enabled", state.enabled),
		)
	}
}
