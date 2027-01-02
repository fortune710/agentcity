package logging

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Options configures the Zap logger, rotating file sink, and optional PostHog OTLP shipping.
type Options struct {
	Level         string
	LogDir        string
	CLIVersion    string
	UserID        string
	SessionID     string
	ShipToPostHog bool
	PostHogToken  string
	PostHogHost   string
	ExtraCore     zapcore.Core
	// ShipWhile, when set, is asked before each entry is shipped, so that a
	// long-running process notices that consent was withdrawn.
	ShipWhile func() bool
	// Service names a server process. It replaces the CLI's name in PostHog and
	// prefixes the platform fields with server_, which leaves os, arch and
	// cli_version free to describe the client of each request.
	Service string
	// Output, when set, receives the log instead of a rotating file.
	Output             io.Writer
	SamplingInitial    int
	SamplingThereafter int
}

// Instance is a constructed logger plus shutdown hook.
type Instance struct {
	Logger   *zap.Logger
	shutdown []func(context.Context) error
	file     *lumberjack.Logger
}

// LogHealth describes the rotating log file for doctor.
type LogHealth struct {
	Path       string
	Exists     bool
	SizeBytes  int64
	LastErrors []string
}

// DefaultLogDir returns ~/.config/agentcity/logs.
func DefaultLogDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".config", "agentcity", "logs"), nil
}

// LogFilePath returns the rotating log file path for dir.
func LogFilePath(dir string) string {
	return filepath.Join(dir, "agentcity.log")
}

// New builds a JSON Zap logger with platform fields, redaction, optional sampling, file sink, and OTLP.
func New(opts Options) (*Instance, error) {
	token, host := ResolvePostHogConfig(opts.PostHogToken, opts.PostHogHost)
	if opts.ShipToPostHog {
		if err := validateProjectToken(token); err != nil {
			return nil, err
		}
	}
	sink, file, err := openSink(opts)
	if err != nil {
		return nil, err
	}

	level := parseLevel(opts.Level)
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "ts"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	encoder := zapcore.NewJSONEncoder(encCfg)

	cores := []zapcore.Core{zapcore.NewCore(encoder, sink, level)}
	if opts.ExtraCore != nil {
		cores = append(cores, levelCore{Core: opts.ExtraCore, min: level})
	}

	inst := &Instance{file: file}
	if opts.ShipToPostHog && token != "" {
		otlpCore, shutdown, err := startOTLP(context.Background(), token, host, opts.Service)
		if err != nil {
			_ = inst.Shutdown(context.Background())
			return nil, err
		}
		// A CLI's logs leave its user's machine; a server's describe itself.
		if opts.Service == "" {
			otlpCore = shippedCore(otlpCore, opts.ShipWhile)
		}
		cores = append(cores, levelCore{Core: otlpCore, min: level})
		inst.shutdown = append(inst.shutdown, shutdown)
	}

	redacted := make([]zapcore.Core, len(cores))
	for i, c := range cores {
		redacted[i] = redactCore{c}
	}
	core := zapcore.NewTee(redacted...)
	if opts.SamplingInitial > 0 {
		thereafter := opts.SamplingThereafter
		if thereafter <= 0 {
			thereafter = 100
		}
		core = zapcore.NewSamplerWithOptions(core, time.Second, opts.SamplingInitial, thereafter)
	}

	logger := zap.New(core).With(platformFields(opts)...)
	inst.Logger = logger
	return inst, nil
}

// openSink returns where log lines go, and the file to close if there is one.
func openSink(opts Options) (zapcore.WriteSyncer, *lumberjack.Logger, error) {
	if opts.Output != nil {
		return zapcore.Lock(zapcore.AddSync(opts.Output)), nil, nil
	}
	dir := opts.LogDir
	if dir == "" {
		var err error
		if dir, err = DefaultLogDir(); err != nil {
			return nil, nil, err
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, nil, fmt.Errorf("create log dir: %w", err)
	}
	file := &lumberjack.Logger{Filename: LogFilePath(dir), MaxSize: 10, MaxBackups: 3, MaxAge: 28, Compress: true}
	return zapcore.AddSync(file), file, nil
}

// Init constructs the default logger and installs it process-wide.
func Init(opts Options) (*Instance, error) {
	inst, err := New(opts)
	if err != nil {
		return nil, err
	}
	SetDefault(inst.Logger)
	defaultMu.Lock()
	defaultInst = inst
	defaultMu.Unlock()
	return inst, nil
}

// ShutdownDefault flushes the process logger installed by Init.
func ShutdownDefault(ctx context.Context) error {
	defaultMu.Lock()
	inst := defaultInst
	defaultInst = nil
	defaultMu.Unlock()
	return inst.Shutdown(ctx)
}

// Shutdown flushes sinks and the OTLP provider.
func (i *Instance) Shutdown(ctx context.Context) error {
	if i == nil {
		return nil
	}
	var first error
	if i.Logger != nil {
		_ = i.Logger.Sync()
	}
	for _, fn := range i.shutdown {
		if err := fn(ctx); err != nil && first == nil {
			first = err
		}
	}
	if i.file != nil {
		if err := i.file.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// InspectLogFile reports rotating log health and recent error lines.
func InspectLogFile(dir string) (LogHealth, error) {
	if dir == "" {
		var err error
		dir, err = DefaultLogDir()
		if err != nil {
			return LogHealth{}, err
		}
	}
	path := LogFilePath(dir)
	h := LogHealth{Path: path}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return h, nil
		}
		return h, err
	}
	h.Exists = true
	h.SizeBytes = info.Size()
	f, err := os.Open(path) //nolint:gosec // doctor inspects the process log path
	if err != nil {
		return h, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if logRecordLevel(line) != "error" {
			continue
		}
		h.LastErrors = append(h.LastErrors, line)
		if len(h.LastErrors) > 5 {
			h.LastErrors = h.LastErrors[len(h.LastErrors)-5:]
		}
	}
	return h, sc.Err()
}

func logRecordLevel(line string) string {
	var rec struct {
		Level string `json:"level"`
	}
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		return ""
	}
	return strings.ToLower(rec.Level)
}

func platformFields(opts Options) []zap.Field {
	version := opts.CLIVersion
	if version == "" {
		version = "dev"
	}
	versionKey, prefix := "cli_version", ""
	var fields []zap.Field
	if opts.Service != "" {
		versionKey, prefix = "server_version", "server_"
		fields = append(fields, zap.String("service", opts.Service))
	}
	fields = append(fields,
		zap.String(versionKey, version),
		zap.String(prefix+"os", runtime.GOOS),
		zap.String(prefix+"os_version", OSVersion()),
		zap.String(prefix+"arch", runtime.GOARCH),
		zap.String("go_version", runtime.Version()),
	)
	if opts.UserID != "" {
		fields = append(fields, zap.String("user_id", opts.UserID))
	}
	if opts.SessionID != "" {
		fields = append(fields, zap.String("session_id", opts.SessionID))
	}
	return fields
}

type levelCore struct {
	zapcore.Core
	min zapcore.Level
}

func (c levelCore) Enabled(l zapcore.Level) bool { return l >= c.min && c.Core.Enabled(l) }

func (c levelCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(ent.Level) {
		return ce.AddCore(ent, c)
	}
	return ce
}

func (c levelCore) With(fields []zapcore.Field) zapcore.Core {
	return levelCore{Core: c.Core.With(fields), min: c.min}
}

func parseLevel(level string) zapcore.Level {
	switch strings.ToLower(level) {
	case "debug":
		return zapcore.DebugLevel
	case "warn", "warning":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

// OSVersion names the running system's release, as the logs do.
func OSVersion() string {
	if data, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		if v := strings.TrimSpace(string(data)); v != "" {
			return v
		}
	}
	return runtime.GOOS
}
