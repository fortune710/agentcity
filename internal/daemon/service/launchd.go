package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
	"time"
)

const launchdLabel = "com.agentcity.daemon"

// bootout returns before the agent has exited, and launchd gives it 20 s.
var (
	launchdPoll        = 200 * time.Millisecond
	launchdExitTimeout = 25 * time.Second
)

var launchdTemplate = template.Must(template.New("plist").Funcs(template.FuncMap{
	"xml": escapeXML,
}).Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>{{.Label}}</string>
  <key>ProgramArguments</key>
  <array>
    <string>{{xml .Spec.Executable}}</string>
{{- range .Spec.Args}}
    <string>{{xml .}}</string>
{{- end}}
  </array>
{{- if .Spec.SearchPath}}
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>{{xml .Spec.SearchPath}}</string>
  </dict>
{{- end}}
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ProcessType</key>
  <string>Background</string>
{{- if .Output}}
  <key>StandardOutPath</key>
  <string>{{xml .Output}}</string>
  <key>StandardErrorPath</key>
  <string>{{xml .Output}}</string>
{{- end}}
</dict>
</plist>
`))

func escapeXML(s string) (string, error) {
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		return "", fmt.Errorf("escape xml: %w", err)
	}
	return b.String(), nil
}

func renderLaunchd(spec Spec) ([]byte, error) {
	if err := checkSpec(spec); err != nil {
		return nil, err
	}
	output := ""
	if spec.LogDir != "" {
		output = path.Join(spec.LogDir, "daemon.out.log")
	}
	var b bytes.Buffer
	err := launchdTemplate.Execute(&b, map[string]any{"Label": launchdLabel, "Spec": spec, "Output": output})
	if err != nil {
		return nil, fmt.Errorf("render plist: %w", err)
	}
	return b.Bytes(), nil
}

type launchd struct {
	home string
	uid  int
	run  Runner
}

func (l *launchd) plist() string {
	return filepath.Join(l.home, "Library", "LaunchAgents", launchdLabel+".plist")
}

func (l *launchd) domain() string { return "gui/" + strconv.Itoa(l.uid) }

func (l *launchd) target() string { return l.domain() + "/" + launchdLabel }

// loaded returns launchd's description of the agent, if it is loaded.
func (l *launchd) loaded(ctx context.Context) (string, bool) {
	out, err := l.run(ctx, "launchctl", "print", l.target())
	return out, err == nil
}

func (l *launchd) Install(ctx context.Context, spec Spec) error {
	data, err := renderLaunchd(spec)
	if err != nil {
		return err
	}
	if spec.LogDir != "" {
		if err := os.MkdirAll(spec.LogDir, 0o700); err != nil {
			return fmt.Errorf("create log dir: %w", err)
		}
	}
	if err := writeDefinition(l.plist(), data); err != nil {
		return err
	}
	// Reload an older definition; bootout fails harmlessly on first install.
	_, _ = l.run(ctx, "launchctl", "bootout", l.target())
	if err := l.waitUnloaded(ctx); err != nil {
		return err
	}
	l.enable(ctx)
	return l.bootstrap(ctx)
}

// enable undoes a disable, without which the agent cannot be loaded.
func (l *launchd) enable(ctx context.Context) {
	_, _ = l.run(ctx, "launchctl", "enable", l.target())
}

// waitUnloaded returns once launchd has forgotten the agent.
func (l *launchd) waitUnloaded(ctx context.Context) error {
	deadline := time.Now().Add(launchdExitTimeout)
	for {
		if _, ok := l.loaded(ctx); !ok {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("launch agent is still running after %s", launchdExitTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(launchdPoll):
		}
	}
}

// bootstrap loads the agent, which starts it. It retries because launchd can
// still be busy just after a bootout.
func (l *launchd) bootstrap(ctx context.Context) error {
	var err error
	for range 5 {
		if _, err = l.run(ctx, "launchctl", "bootstrap", l.domain(), l.plist()); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("load launch agent: %w", err)
}

func (l *launchd) Uninstall(ctx context.Context) error {
	if err := l.Stop(ctx); err != nil {
		return err
	}
	return removeDefinition(l.plist())
}

func (l *launchd) Start(ctx context.Context) error {
	if err := requireInstalled(l.plist()); err != nil {
		return err
	}
	if _, ok := l.loaded(ctx); !ok {
		l.enable(ctx)
		if err := l.bootstrap(ctx); err != nil {
			return err
		}
	}
	if _, err := l.run(ctx, "launchctl", "kickstart", l.target()); err != nil {
		return fmt.Errorf("start launch agent: %w", err)
	}
	return nil
}

// Stop unloads the agent; KeepAlive would restart a merely killed process.
func (l *launchd) Stop(ctx context.Context) error {
	if _, ok := l.loaded(ctx); !ok {
		return nil
	}
	_, err := l.run(ctx, "launchctl", "bootout", l.target())
	// Error 36 only says that the agent is still on its way out.
	if err != nil && !strings.Contains(err.Error(), "Operation now in progress") {
		return fmt.Errorf("stop launch agent: %w", err)
	}
	return l.waitUnloaded(ctx)
}

func (l *launchd) Status(ctx context.Context) (Status, error) {
	status := Status{State: NotInstalled, Definition: l.plist()}
	ok, err := installed(l.plist())
	if err != nil || !ok {
		return status, err
	}
	status.State, status.Enabled = Stopped, !l.disabled(ctx)
	if out, loaded := l.loaded(ctx); loaded && strings.Contains(out, "state = running") {
		status.State = Running
	}
	return status, nil
}

// disabled reports whether the user switched the agent off, for instance in
// System Settings, which leaves the plist in place.
func (l *launchd) disabled(ctx context.Context) bool {
	out, err := l.run(ctx, "launchctl", "print-disabled", l.domain())
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		name, value, found := strings.Cut(line, "=>")
		if found && strings.Trim(strings.TrimSpace(name), `"`) == launchdLabel {
			value = strings.TrimSpace(value)
			return value == "disabled" || value == "true"
		}
	}
	return false
}
