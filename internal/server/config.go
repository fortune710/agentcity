package server

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const minSecretLen = 32

var hostPattern = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*$`)

// numberPattern is a last label that makes a browser read a name as IPv4.
var numberPattern = regexp.MustCompile(`^([0-9]+|0x[0-9a-f]*)$`)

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
	host, ok := originHost(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1"
	if !ok || (u.Scheme != "https" && (u.Scheme != "http" || !local)) {
		return "", bad
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return "", bad
		}
		if byDefault := map[string]int{"http": 80, "https": 443}; port != byDefault[u.Scheme] {
			host += ":" + strconv.Itoa(port)
		}
	}
	return u.Scheme + "://" + host, nil
}

// originHost writes a host as browsers do, or says that it cannot: a name in
// another script has to be given in its punycode form.
func originHost(host string) (string, bool) {
	if ip, err := netip.ParseAddr(host); err == nil {
		switch {
		case ip.Zone() != "" || ip.Is4In6():
			return "", false
		case ip.Is6():
			return "[" + ip.String() + "]", true
		}
		return ip.String(), true
	}
	host = strings.ToLower(host)
	labels := strings.Split(host, ".")
	// A browser reads a name that ends in a number as an IPv4 address.
	if numberPattern.MatchString(labels[len(labels)-1]) || !hostPattern.MatchString(host) {
		return "", false
	}
	return host, true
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
