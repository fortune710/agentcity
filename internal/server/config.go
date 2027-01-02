package server

import (
	"errors"
	"fmt"
	"strconv"
)

const minSecretLen = 32

// Config is what the server reads from its environment.
type Config struct {
	Port          int
	MongoURI      string
	MongoDatabase string
	RedisURL      string
	LogLevel      string
	PostHogToken  string
	PostHogHost   string
	SessionSecret string // keys the hashes of session tokens
}

// LoadConfig reads the environment. Errors name variables and never their values.
func LoadConfig(getenv func(string) string) (Config, error) {
	or := func(name, fallback string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return fallback
	}
	cfg := Config{
		MongoURI:      getenv("MONGODB_URI"),
		MongoDatabase: or("MONGODB_DATABASE", "agentcity"),
		RedisURL:      getenv("REDIS_URL"),
		LogLevel:      or("LOG_LEVEL", "info"),
		PostHogToken:  getenv("POSTHOG_PROJECT_TOKEN"),
		PostHogHost:   getenv("POSTHOG_HOST"),
		SessionSecret: getenv("SESSION_TOKEN_SECRET"),
	}
	var err error
	if cfg.Port, err = Port(getenv); err != nil {
		return Config{}, err
	}
	if cfg.MongoURI == "" {
		return Config{}, errors.New("MONGODB_URI is not set")
	}
	if cfg.RedisURL == "" {
		return Config{}, errors.New("REDIS_URL is not set")
	}
	if len(cfg.SessionSecret) < minSecretLen {
		return Config{}, fmt.Errorf("SESSION_TOKEN_SECRET must be at least %d characters", minSecretLen)
	}
	return cfg, nil
}

// Port is the port the server listens on: PORT, or 8080.
func Port(getenv func(string) string) (int, error) {
	value := getenv("PORT")
	if value == "" {
		return 8080, nil
	}
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("PORT must be a number from 1 to 65535")
	}
	return port, nil
}
