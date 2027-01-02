package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getenv(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestLoadConfig(t *testing.T) {
	required := map[string]string{"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache:6379"}
	cfg, err := LoadConfig(getenv(required))
	require.NoError(t, err)
	assert.Equal(t, Config{
		Port: 8080, MongoURI: "mongodb://db", MongoDatabase: "agentcity",
		RedisURL: "redis://cache:6379", LogLevel: "info",
	}, cfg)

	full := map[string]string{
		"PORT": "9000", "MONGODB_URI": "mongodb://db", "MONGODB_DATABASE": "city",
		"REDIS_URL": "redis://cache", "LOG_LEVEL": "debug",
		"POSTHOG_PROJECT_TOKEN": "phc_x", "POSTHOG_HOST": "https://eu.i.posthog.com",
	}
	cfg, err = LoadConfig(getenv(full))
	require.NoError(t, err)
	assert.Equal(t, 9000, cfg.Port)
	assert.Equal(t, "city", cfg.MongoDatabase)
	assert.Equal(t, "phc_x", cfg.PostHogToken)
	assert.Equal(t, "https://eu.i.posthog.com", cfg.PostHogHost)
}

func TestLoadConfigNamesWhatIsWrong(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"MONGODB_URI": {"REDIS_URL": "redis://cache"},
		"REDIS_URL":   {"MONGODB_URI": "mongodb://secret@db"},
		"PORT":        {"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache", "PORT": "70000"},
	} {
		_, err := LoadConfig(getenv(vars))
		require.ErrorContains(t, err, name)
		assert.NotContains(t, err.Error(), "secret")
	}
}
