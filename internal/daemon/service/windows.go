package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"text/template"
	"time"
	"unicode/utf16"
)

// windowsTaskName includes the account, because task names are shared by
// everyone on the machine.
func windowsTaskName(user string) string {
	user = strings.NewReplacer(`\`, "-", "/", "-", ":", "-", "*", "-", "?", "-",
		`"`, "-", "<", "-", ">", "-", "|", "-").Replace(user)
	return "AgentCity Daemon (" + user + ")"
}

// Task Scheduler replaces %NAME% in a command before starting it.
var windowsVariable = regexp.MustCompile(`%[^%]+%`)

// A logon trigger and principal naming the user need no administrator rights.
var windowsTemplate = template.Must(template.New("task").Funcs(template.FuncMap{
	"xml": escapeXML,
}).Parse(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.4" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>AgentCity background daemon</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>{{xml .User}}</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>{{xml .User}}</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>10</Count>
    </RestartOnFailure>
    <Hidden>true</Hidden>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>{{xml .Command}}</Command>
      <Arguments>{{xml .Arguments}}</Arguments>
    </Exec>
  </Actions>
</Task>
`))

// windowsArg quotes one argument the way CommandLineToArgvW reads it.
func windowsArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, r := range s {
		switch r {
		case '\\':
			slashes++
			continue
		case '"':
			// Backslashes before a quote are doubled, and the quote escaped.
			slashes = slashes*2 + 1
		}
		b.WriteString(strings.Repeat(`\`, slashes))
		slashes = 0
		b.WriteRune(r)
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}

func renderWindowsTask(spec Spec, user string) ([]byte, error) {
	if err := checkSpec(spec); err != nil {
		return nil, err
	}
	args := make([]string, 0, len(spec.Args))
	for _, a := range spec.Args {
		args = append(args, windowsArg(a))
	}
	command := strings.Join(args, " ")
	if windowsVariable.MatchString(spec.Executable) || windowsVariable.MatchString(command) {
		return nil, errors.New("task scheduler would expand the %NAME% in the program path or arguments")
	}
	var b bytes.Buffer
	err := windowsTemplate.Execute(&b, map[string]any{
		"User": user, "Command": spec.Executable, "Arguments": command,
	})
	if err != nil {
		return nil, fmt.Errorf("render task: %w", err)
	}
	return b.Bytes(), nil
}

func utf16LE(data []byte) []byte {
	units := utf16.Encode([]rune("\ufeff" + string(data)))
	out := make([]byte, 0, 2*len(units))
	for _, u := range units {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

type taskScheduler struct {
	user string
	name string
	run  Runner
}

// state is the task's state name, or "" without a task. PowerShell is used
// because schtasks prints localized text.
func (w *taskScheduler) state(ctx context.Context) (string, error) {
	name := strings.ReplaceAll(w.name, "'", "''")
	out, err := w.run(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"try { (Get-ScheduledTask -TaskName '"+name+"' -TaskPath '\\' -ErrorAction Stop).State } "+
			"catch { if ($_.CategoryInfo.Category -eq 'ObjectNotFound') { exit 0 }; Write-Output $_; exit 1 }")
	if err != nil {
		return "", fmt.Errorf("query scheduled task: %w", err)
	}
	// Warnings can share the output with the state.
	for _, line := range strings.Split(out, "\n") {
		switch state := strings.TrimSpace(line); state {
		case "Unknown", "Disabled", "Queued", "Ready", "Running":
			return state, nil
		}
	}
	if text := strings.TrimSpace(out); text != "" {
		return "", fmt.Errorf("query scheduled task: unexpected output %q", text)
	}
	return "", nil
}

func (w *taskScheduler) task(ctx context.Context, verb string, extra ...string) error {
	args := append([]string{verb, "/TN", w.name}, extra...)
	if _, err := w.run(ctx, "schtasks", args...); err != nil {
		return fmt.Errorf("scheduled task %s: %w", strings.ToLower(verb[1:]), err)
	}
	return nil
}

// end stops the task and waits, because ending it is asynchronous.
func (w *taskScheduler) end(ctx context.Context) error {
	if err := w.task(ctx, "/End"); err != nil {
		return err
	}
	deadline := time.Now().Add(exitTimeout)
	for {
		state, err := w.state(ctx)
		if err != nil || state != "Running" {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("scheduled task is still running after %s", exitTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(exitPoll):
		}
	}
}

func (w *taskScheduler) Install(ctx context.Context, spec Spec) error {
	data, err := renderWindowsTask(spec, w.user)
	if err != nil {
		return err
	}
	// Replacing the definition would leave the old program running.
	state, err := w.state(ctx)
	if err != nil {
		return err
	}
	if state == "Running" {
		if err := w.end(ctx); err != nil {
			return err
		}
	}
	file, err := os.CreateTemp("", "agentcity-task-*.xml")
	if err != nil {
		return fmt.Errorf("create task file: %w", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(utf16LE(data))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write task file: %w", err)
	}
	if err := w.task(ctx, "/Create", "/XML", file.Name(), "/F"); err != nil {
		return err
	}
	return w.task(ctx, "/Run")
}

func (w *taskScheduler) Uninstall(ctx context.Context) error {
	state, err := w.state(ctx)
	if err != nil || state == "" {
		return err
	}
	if err := w.end(ctx); err != nil {
		return err
	}
	return w.task(ctx, "/Delete", "/F")
}

func (w *taskScheduler) Start(ctx context.Context) error {
	state, err := w.state(ctx)
	if err != nil {
		return err
	}
	if state == "" {
		return ErrNotInstalled
	}
	return w.task(ctx, "/Run")
}

func (w *taskScheduler) Stop(ctx context.Context) error {
	state, err := w.state(ctx)
	if err != nil || state == "" {
		return err
	}
	return w.end(ctx)
}

func (w *taskScheduler) Status(ctx context.Context) (Status, error) {
	status := Status{State: NotInstalled, Definition: "Task Scheduler: " + w.name}
	state, err := w.state(ctx)
	if err != nil || state == "" {
		return status, err
	}
	status.State, status.Enabled = Stopped, state != "Disabled"
	if state == "Running" {
		status.State = Running
	}
	return status, nil
}
