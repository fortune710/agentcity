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

// unitIn locates the unit file for the search path of the user manager. The
// path starts with $XDG_CONFIG_HOME/systemd/user.control, as the manager itself
// has it: neither this shell's value nor one imported later reaches it.
func (s *systemd) unitIn(searchPath string) string {
	base := filepath.Join(s.home, ".config")
	first, _, found := strings.Cut(strings.TrimSpace(searchPath), "/systemd/user.control")
	// systemctl may quote a path with special characters.
	first = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\'`, `'`).Replace(strings.TrimLeft(first, `$'"`))
	if found && filepath.IsAbs(first) {
		base = filepath.FromSlash(first)
	}
	return filepath.Join(base, "systemd", "user", systemdUnit)
}

// unit asks the manager where the unit file goes. Containers and some WSL
// setups have no user session to ask.
func (s *systemd) unit(ctx context.Context) (string, error) {
	searchPath, err := s.ctl(ctx, "show", "-p", "UnitPath", "--value")
	if err != nil {
		return "", fmt.Errorf("no systemd user session: %w: %w", ErrUnsupported, err)
	}
	return s.unitIn(searchPath), nil
}

func (s *systemd) ctl(ctx context.Context, args ...string) (string, error) {
	return s.run(ctx, "systemctl", append([]string{"--user"}, args...)...)
}

func (s *systemd) Install(ctx context.Context, spec Spec) error {
	data, err := renderSystemd(spec)
	if err != nil {
		return err
	}
	unit, err := s.unit(ctx)
	if err != nil {
		return err
	}
	if err := writeDefinition(unit, data); err != nil {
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
func (s *systemd) active(ctx context.Context) (bool, error) {
	// It exits non-zero for "no", so the printed word decides.
	out, err := s.ctl(ctx, "is-active", systemdUnit)
	switch strings.TrimSpace(out) {
	case "active", "activating", "reloading":
		return true, nil
	case "inactive", "deactivating", "failed", "unknown":
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("query systemd: %w", err)
	}
	return false, nil
}

func (s *systemd) Uninstall(ctx context.Context) error {
	unit, err := s.unit(ctx)
	if err != nil {
		return err
	}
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
	unit, err := s.unit(ctx)
	if err != nil {
		return err
	}
	if err := requireInstalled(unit); err != nil {
		return err
	}
	if _, err := s.ctl(ctx, "start", systemdUnit); err != nil {
		return fmt.Errorf("start systemd unit: %w", err)
	}
	return nil
}

func (s *systemd) Stop(ctx context.Context) error {
	unit, err := s.unit(ctx)
	if err != nil {
		return err
	}
	ok, err := installed(unit)
	if err != nil {
		return err
	}
	if !ok {
		if running, err := s.active(ctx); err != nil || !running {
			return err
		}
	}
	if _, err := s.ctl(ctx, "stop", systemdUnit); err != nil {
		return fmt.Errorf("stop systemd unit: %w", err)
	}
	return nil
}

func (s *systemd) Status(ctx context.Context) (Status, error) {
	unit, err := s.unit(ctx)
	if err != nil {
		return Status{State: NotInstalled}, err
	}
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
