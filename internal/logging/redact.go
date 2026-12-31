package logging

import (
	"os"
	"regexp"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	bearerRE  = regexp.MustCompile(`(?i)(bearer\s+)\S+`)
	tokenRE   = regexp.MustCompile(`\b(?:phc|gho|ghp)_[A-Za-z0-9._\-]+`)
	sessionRE = regexp.MustCompile(`(?i)(session_token=)\S+`)
)

var blockedKeys = map[string]struct{}{
	"file_content": {},
	"source":       {},
}

// RedactString scrubs bearer tokens, PostHog/GitHub secrets, session tokens, and $HOME prefixes.
func RedactString(s string) string {
	if s == "" {
		return s
	}
	out := bearerRE.ReplaceAllString(s, `${1}[REDACTED]`)
	out = tokenRE.ReplaceAllString(out, "[REDACTED]")
	out = sessionRE.ReplaceAllString(out, `${1}[REDACTED]`)
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
		out = strings.ReplaceAll(out, home, "~")
	}
	return out
}

// RedactFields drops file_content/source keys and scrubs secret values.
func RedactFields(fields []zap.Field) []zap.Field {
	if len(fields) == 0 {
		return fields
	}
	out := make([]zap.Field, 0, len(fields))
	for _, f := range fields {
		if _, blocked := blockedKeys[f.Key]; blocked {
			continue
		}
		if f.Type == zapcore.StringType {
			f.String = RedactString(f.String)
		}
		out = append(out, f)
	}
	return out
}

type redactCore struct{ zapcore.Core }

func (c redactCore) With(fields []zapcore.Field) zapcore.Core {
	return redactCore{c.Core.With(RedactFields(fields))}
}

func (c redactCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(ent.Level) {
		return ce.AddCore(ent, c)
	}
	return ce
}

func (c redactCore) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	ent.Message = RedactString(ent.Message)
	return c.Core.Write(ent, RedactFields(fields))
}
