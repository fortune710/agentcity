package logging

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	bearerRE  = regexp.MustCompile(`(?i)(bearer\s+)\S+`)
	tokenRE   = regexp.MustCompile(`\b(?:phc|phx|gho|ghp)_[A-Za-z0-9._\-]+`)
	sessionRE = regexp.MustCompile(`(?i)(session_token"?\s*[:=]\s*"?)([^"\s&,}]+)`)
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
		out = replaceHome(out, home)
	}
	return out
}

// replaceHome writes home as "~", and leaves alone a folder beside it whose
// name only starts the same way.
func replaceHome(s, home string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, home)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		rest := s[i+len(home):]
		b.WriteString(s[:i])
		if rest == "" || strings.IndexByte("/\\:\"' ,)]\n", rest[0]) >= 0 {
			b.WriteString("~")
		} else {
			b.WriteString(home)
		}
		s = rest
	}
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
		out = append(out, redactField(f))
	}
	return out
}

func redactField(f zap.Field) zap.Field {
	switch f.Type {
	case zapcore.StringType:
		f.String = RedactString(f.String)
		return f
	case zapcore.ByteStringType, zapcore.BinaryType:
		if b, ok := f.Interface.([]byte); ok {
			return zap.ByteString(f.Key, []byte(RedactString(string(b))))
		}
		return f
	case zapcore.ErrorType:
		if err, ok := f.Interface.(error); ok && err != nil {
			return zap.String(f.Key, RedactString(err.Error()))
		}
		return f
	case zapcore.StringerType:
		if s, ok := f.Interface.(fmt.Stringer); ok && s != nil {
			return zap.String(f.Key, RedactString(s.String()))
		}
		return f
	case zapcore.ReflectType, zapcore.ObjectMarshalerType, zapcore.ArrayMarshalerType, zapcore.InlineMarshalerType:
		return zap.Any(f.Key, redactAny(f.Interface))
	default:
		return f
	}
}

func redactAny(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		return RedactString(x)
	case []byte:
		return []byte(RedactString(string(x)))
	case error:
		return RedactString(x.Error())
	case fmt.Stringer:
		return RedactString(x.String())
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if _, blocked := blockedKeys[k]; blocked {
				continue
			}
			out[k] = redactAny(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactAny(val)
		}
		return out
	default:
		return v
	}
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
