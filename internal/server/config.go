package server

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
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
	// TrustedProxies may say who a request is from, in X-Forwarded-For.
	TrustedProxies []netip.Prefix
	Limits         Limits // what a user may store, and how often

	GitHubClientID     string // the OAuth app that people sign in with
	GitHubClientSecret string
	GitHubAPIURL       string
	GitHubURL          string // where browsers sign in
	PublicURL          string // the website's address, if there is one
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

		GitHubClientID:     getenv("GITHUB_OAUTH_CLIENT_ID"),
		GitHubClientSecret: getenv("GITHUB_OAUTH_CLIENT_SECRET"),
		GitHubAPIURL:       or("GITHUB_API_URL", "https://api.github.com"),
		GitHubURL:          or("GITHUB_WEB_URL", "https://github.com"),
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
	if cfg.TrustedProxies, err = proxies(getenv("TRUSTED_PROXIES")); err != nil {
		return Config{}, err
	}
	if cfg.Limits, err = limitsFrom(getenv); err != nil {
		return Config{}, err
	}
	if cfg.PublicURL, err = publicURL(getenv); err != nil {
		return Config{}, err
	}
	if cfg.GitHubClientID == "" || cfg.GitHubClientSecret == "" {
		return Config{}, errors.New("GITHUB_OAUTH_CLIENT_ID and GITHUB_OAUTH_CLIENT_SECRET must both be set")
	}
	return cfg, nil
}

// publicURL is the website's origin: PUBLIC_URL, or https on SITE_ADDRESS. It
// is written as browsers write an Origin header, which is compared with it.
func publicURL(getenv func(string) string) (string, error) {
	value := getenv("PUBLIC_URL")
	if value == "" {
		site := getenv("SITE_ADDRESS")
		if site == "" {
			return "", nil
		}
		value = "https://" + site
	}
	bad := errors.New("PUBLIC_URL (or SITE_ADDRESS) must name the website, such as https://city.example.com")
	u, err := url.Parse(strings.TrimSuffix(value, "/"))
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", bad
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", bad
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	} else {
		host = strings.TrimSuffix(host, ":80")
	}
	return u.Scheme + "://" + host, nil
}

// proxies reads a comma-separated list of addresses and networks.
func proxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	bad := errors.New("TRUSTED_PROXIES must list addresses or networks such as 172.18.0.0/16")
	for _, item := range strings.Split(list, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, bad
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		// Peers are compared as IPv4, never as IPv4 written in IPv6.
		if addr := prefix.Addr(); addr.Is4In6() {
			if prefix.Bits() < 96 {
				return nil, bad
			}
			prefix = netip.PrefixFrom(addr.Unmap(), prefix.Bits()-96)
		}
		out = append(out, prefix.Masked())
	}
	return out, nil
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
