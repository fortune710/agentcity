package logging

import (
	"encoding/json"
	"regexp"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Shipped logs leave the machine, so they also leave out where things are and
// what they are called. The local log file keeps both.
var (
	locationKeys = map[string]struct{}{"path": {}, "old_path": {}, "root": {}, "dir": {}, "file": {}}
	// pathStartRE finds where a path begins: an absolute, home or drive path
	// after a space or punctuation, one joined to a word by a colon, or a
	// relative path to a file. Groups 2, 4 and 6 are the path.
	pathStartRE = regexp.MustCompile(`(^|[\s"'=(\[{<,|])(~|[A-Za-z]:[/\\]|[/\\])` +
		`|(:)([/\\][^/\\])` + // "dir:/srv", but not "http://"
		`|(^|[\s"'=(\[{<,|])([^\s"'=(\[{<,|:/\\]+(?:[/\\][^\s"':/\\]*)*[/\\][^\s"':/\\]*\.[A-Za-z0-9]{1,8}\b)`)
	// systemReasons are what the system says went wrong. They name nothing.
	systemReasons = []string{
		"no such file or directory", "permission denied", "operation not permitted", "file exists",
		"not a directory", "is a directory", "directory not empty", "file name too long",
		"too many open files", "too many levels of symbolic links", "no space left on device",
		"read-only file system", "input/output error", "resource busy", "invalid argument",
		"The system cannot find the file specified.", "The system cannot find the path specified.",
		"Access is denied.", "context canceled", "context deadline exceeded",
	}
)

// withoutPaths drops everything from the first path on. Where a path ends
// cannot be told, as names hold spaces, quotes and colons.
func withoutPaths(s string) string {
	at := pathStartRE.FindStringSubmatchIndex(s)
	if at == nil {
		return s
	}
	start := max(at[4], at[8], at[12]) // the others are -1
	out := s[:start] + "[path]"
	for _, reason := range systemReasons {
		if strings.HasSuffix(s, ": "+reason) {
			return out + ": " + reason
		}
	}
	return out
}

// anonymize drops the fields that name places and scrubs paths from the rest.
// Errors have already been turned into strings by redaction.
func anonymize(fields []zapcore.Field) []zapcore.Field {
	out := make([]zapcore.Field, 0, len(fields))
	for _, f := range fields {
		if _, named := locationKeys[f.Key]; named {
			continue
		}
		switch f.Type {
		case zapcore.StringType:
			f.String = withoutPaths(f.String)
		case zapcore.ReflectType, zapcore.ArrayMarshalerType, zapcore.ObjectMarshalerType:
			f = scrubbedJSON(f)
		}
		out = append(out, f)
	}
	return out
}

func scrubbedJSON(f zapcore.Field) zapcore.Field {
	enc := zapcore.NewMapObjectEncoder()
	f.AddTo(enc)
	// Each string in it is scrubbed by itself, so that one path does not take
	// the rest of the value with it.
	var value any
	raw, err := json.Marshal(enc.Fields[f.Key])
	if err == nil {
		err = json.Unmarshal(raw, &value)
	}
	if err == nil {
		raw, err = json.Marshal(scrubbed(value))
	}
	if err != nil {
		return zap.String(f.Key, "[unencodable]")
	}
	return zap.String(f.Key, string(raw))
}

func scrubbed(v any) any {
	switch x := v.(type) {
	case string:
		return withoutPaths(x)
	case []any:
		for i := range x {
			x[i] = scrubbed(x[i])
		}
	case map[string]any:
		out := make(map[string]any, len(x))
		for key, value := range x {
			if _, named := locationKeys[key]; !named {
				out[withoutPaths(key)] = scrubbed(value)
			}
		}
		return out
	}
	return v
}

// remoteCore writes to the exporter, if that is still allowed.
type remoteCore struct {
	zapcore.Core
	allowed func() bool // nil when consent cannot change
}

func shippedCore(core zapcore.Core, allowed func() bool) zapcore.Core {
	return remoteCore{Core: core, allowed: allowed}
}

func (c remoteCore) With(fields []zapcore.Field) zapcore.Core {
	return remoteCore{Core: c.Core.With(anonymize(fields)), allowed: c.allowed}
}

func (c remoteCore) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	if c.allowed != nil && !c.allowed() {
		return nil
	}
	ent.Message = withoutPaths(ent.Message)
	return c.Core.Write(ent, anonymize(fields))
}
