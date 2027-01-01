package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

const systemdUnit = "agentcity.service"

// systemdQuote quotes a value for a unit file. % starts a specifier, and in
// ExecStart $ starts a variable.
func systemdQuote(s string, command bool) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(s)
	if command {
		s = strings.ReplaceAll(s, "$", "$$")
	}
	return `"` + s + `"`
}

// systemdProgram is the start of ExecStart. systemd does not expand $ in the
// program name and refuses quotes and backslashes there, but accepts them in an
// argument, so env runs such a path.
func systemdProgram(path string) ([]string, error) {
	if !strings.ContainsAny(path, `"'\`) {
		return []string{systemdQuote(path, false)}, nil
	}
	if strings.Contains(path, "=") {
		return nil, fmt.Errorf("cannot run %q from a systemd unit: move agentcity to a simpler path", path)
	}
	return []string{`"/usr/bin/env"`, systemdQuote(path, true)}, nil
}

func renderSystemd(spec Spec) ([]byte, error) {
	if err := checkSpec(spec); err != nil {
		return nil, err
	}
	command, err := systemdProgram(spec.Executable)
	if err != nil {
		return nil, err
	}
	for _, arg := range spec.Args {
		command = append(command, systemdQuote(arg, true))
	}
	var b strings.Builder
	b.WriteString("[Unit]\nDescription=AgentCity background daemon\n\n[Service]\n")
	b.WriteString("ExecStart=" + strings.Join(command, " ") + "\n")
	if spec.SearchPath != "" {
		b.WriteString("Environment=" + systemdQuote("PATH="+spec.SearchPath, false) + "\n")
	}
	b.WriteString("Restart=on-failure\nRestartSec=5\n\n[Install]\nWantedBy=default.target\n")
	return []byte(b.String()), nil
}

type systemd struct {
	home string
	run  Runner
}

// unitIn locates the unit file for the environment of the user manager, which
// can differ from this process's: XDG_CONFIG_HOME set in a shell profile does
// not reach systemd.
func (s *systemd) unitIn(environment string) string {
	base := filepath.Join(s.home, ".config")
	for _, line := range strings.Split(environment, "\n") {
		value, found := strings.CutPrefix(line, "XDG_CONFIG_HOME=")
		if !found {
			continue
		}
		// systemctl prints values with special characters as $'...'.
		if quoted, ok := strings.CutPrefix(value, "$'"); ok {
			value = strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(strings.TrimSuffix(quoted, "'"))
		}
		if filepath.IsAbs(value) {
			base = value
		}
	}
	return filepath.Join(base, "systemd", "user", systemdUnit)
}

func (s *systemd) unit(ctx context.Context) string {
	environment, err := s.ctl(ctx, "show-environment")
	if err != nil {
		environment = ""
	}
	return s.unitIn(environment)
}

func (s *systemd) ctl(ctx context.Context, args ...string) (string, error) {
	return s.run(ctx, "systemctl", append([]string{"--user"}, args...)...)
}

func (s *systemd) Install(ctx context.Context, spec Spec) error {
	data, err := renderSystemd(spec)
	if err != nil {
		return err
	}
	// Containers and some WSL setups have no user session to talk to.
	environment, err := s.ctl(ctx, "show-environment")
	if err != nil {
		return fmt.Errorf("no systemd user session: %w: %w", ErrUnsupported, err)
	}
	if err := writeDefinition(s.unitIn(environment), data); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", systemdUnit}, {"restart", systemdUnit}} {
		if _, err := s.ctl(ctx, args...); err != nil {
			return fmt.Errorf("install systemd unit: %w", err)
		}
	}
	return nil
}

// active reports whether the daemon runs, even if its unit file is gone.
func (s *systemd) active(ctx context.Context) bool {
	out, _ := s.ctl(ctx, "is-active", systemdUnit)
	state := strings.TrimSpace(out)
	return state == "active" || state == "activating" || state == "reloading"
}

func (s *systemd) Uninstall(ctx context.Context) error {
	unit := s.unit(ctx)
	ok, err := installed(unit)
	if err != nil {
		return err
	}
	if !ok {
		return s.Stop(ctx)
	}
	if _, err := s.ctl(ctx, "disable", "--now", systemdUnit); err != nil {
		return fmt.Errorf("disable systemd unit: %w", err)
	}
	if err := removeDefinition(unit); err != nil {
		return err
	}
	if _, err := s.ctl(ctx, "daemon-reload"); err != nil {
		return fmt.Errorf("reload systemd: %w", err)
	}
	return nil
}

func (s *systemd) Start(ctx context.Context) error {
	if err := requireInstalled(s.unit(ctx)); err != nil {
		return err
	}
	if _, err := s.ctl(ctx, "start", systemdUnit); err != nil {
		return fmt.Errorf("start systemd unit: %w", err)
	}
	return nil
}

func (s *systemd) Stop(ctx context.Context) error {
	ok, err := installed(s.unit(ctx))
	if err != nil || (!ok && !s.active(ctx)) {
		return err
	}
	if _, err := s.ctl(ctx, "stop", systemdUnit); err != nil {
		return fmt.Errorf("stop systemd unit: %w", err)
	}
	return nil
}

func (s *systemd) Status(ctx context.Context) (Status, error) {
	unit := s.unit(ctx)
	status := Status{State: NotInstalled, Definition: unit}
	ok, err := installed(unit)
	if err != nil || !ok {
		return status, err
	}
	// Both commands exit non-zero for "no", so the printed word decides.
	out, err := s.ctl(ctx, "is-active", systemdUnit)
	switch strings.TrimSpace(out) {
	case "active":
		status.State = Running
	case "inactive", "activating", "deactivating", "reloading", "failed", "unknown":
		status.State = Stopped
	default:
		if err != nil {
			return status, fmt.Errorf("query systemd: %w", err)
		}
		status.State = Stopped
	}
	enabled, _ := s.ctl(ctx, "is-enabled", systemdUnit)
	status.Enabled = strings.TrimSpace(enabled) == "enabled"
	return status, nil
}
