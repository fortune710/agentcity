package logging

import (
	"encoding/json"
	"regexp"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Shipped logs leave the machine, so they also leave out where things are and
// what they are called. The local log file keeps both.
var (
	locationKeys = map[string]struct{}{"path": {}, "old_path": {}, "root": {}, "dir": {}, "file": {}}
	// A path runs to the next colon or quote, as it can hold spaces.
	pathRE = regexp.MustCompile(`(^|[\s"'=(\[,])(?:~|[A-Za-z]:)?[/\\][^:"'\n]*`)
)

func withoutPaths(s string) string { return pathRE.ReplaceAllString(s, "${1}[path]") }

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
	raw, err := json.Marshal(enc.Fields[f.Key])
	if err != nil {
		return zap.String(f.Key, "[unencodable]")
	}
	return zap.String(f.Key, withoutPaths(string(raw)))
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
