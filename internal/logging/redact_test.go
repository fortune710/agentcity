package logging_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

func TestRedactStringScrubsSecretsAndHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "bearer", in: "Authorization Bearer phc_secretvalue", want: "Authorization Bearer [REDACTED]"},
		{name: "phc", in: "token=phc_abc123XYZ", want: "token=[REDACTED]"},
		{name: "gho", in: "gho_githuboauth", want: "[REDACTED]"},
		{name: "ghp", in: "pat ghp_personal", want: "pat [REDACTED]"},
		{name: "session", in: "session_token=supersecret", want: "session_token=[REDACTED]"},
		{name: "home", in: filepath.Join(home, "proj", "main.go"), want: filepath.Join("~", "proj", "main.go")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, logging.RedactString(tc.in))
		})
	}
}

func TestRedactFieldsDropsFileContentAndSource(t *testing.T) {
	fields := logging.RedactFields([]zap.Field{
		zap.String("file_content", "package main"),
		zap.String("source", "func leak() {}"),
		zap.String("city_id", "city-1"),
		zap.String("note", "phc_shouldgo"),
	})
	keys := map[string]string{}
	for _, f := range fields {
		keys[f.Key] = f.String
	}
	_, hasContent := keys["file_content"]
	_, hasSource := keys["source"]
	assert.False(t, hasContent)
	assert.False(t, hasSource)
	assert.Equal(t, "city-1", keys["city_id"])
	assert.Equal(t, "[REDACTED]", keys["note"])
}

func TestSecretsNeverReachRotatingFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	inst, err := logging.New(logging.Options{Level: "info", LogDir: dir})
	require.NoError(t, err)

	inst.Logger.Info("login Bearer phc_live_token",
		zap.String("path", filepath.Join(home, "secret.go")),
		zap.String("file_content", "package leak"),
		zap.String("source", "should-not-appear"),
		zap.String("github", "gho_abc"),
	)
	require.NoError(t, inst.Shutdown(context.Background()))

	data, err := os.ReadFile(filepath.Join(dir, "agentcity.log"))
	require.NoError(t, err)
	text := string(data)
	assert.NotContains(t, text, "phc_live_token")
	assert.NotContains(t, text, "gho_abc")
	assert.NotContains(t, text, "package leak")
	assert.NotContains(t, text, "should-not-appear")
	assert.NotContains(t, text, home)
	assert.Contains(t, text, "[REDACTED]")
}
