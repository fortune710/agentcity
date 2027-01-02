package server

import (
	"maps"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getenv(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestLoadConfig(t *testing.T) {
	secret := strings.Repeat("s", 32)
	required := map[string]string{
		"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache:6379", "SESSION_TOKEN_SECRET": secret,
		"GITHUB_OAUTH_CLIENT_ID": "id", "GITHUB_OAUTH_CLIENT_SECRET": "app-secret",
	}
	cfg, err := LoadConfig(getenv(required))
	require.NoError(t, err)
	assert.Equal(t, Config{
		Port: 8080, MongoURI: "mongodb://db", MongoDatabase: "agentcity",
		RedisURL: "redis://cache:6379", LogLevel: "info", SessionSecret: secret, Limits: Limits{}.withDefaults(),
		GitHubClientID: "id", GitHubClientSecret: "app-secret", GitHubAPIURL: "https://api.github.com",
		GitHubURL: "https://github.com",
	}, cfg)

	full := map[string]string{
		"SESSION_TOKEN_SECRET": secret, "GITHUB_OAUTH_CLIENT_ID": "id", "GITHUB_OAUTH_CLIENT_SECRET": "app-secret",
		"PORT": "9000", "MONGODB_URI": "mongodb://db", "MONGODB_DATABASE": "city",
		"REDIS_URL": "redis://cache", "LOG_LEVEL": "debug",
		"POSTHOG_PROJECT_TOKEN": "phc_x", "POSTHOG_HOST": "https://eu.i.posthog.com",
		"TRUSTED_PROXIES": "172.18.0.0/16, 127.0.0.1,::1",
	}
	cfg, err = LoadConfig(getenv(full))
	require.NoError(t, err)
	assert.Equal(t, 9000, cfg.Port)
	assert.Equal(t, "city", cfg.MongoDatabase)
	assert.Equal(t, "phc_x", cfg.PostHogToken)
	assert.Equal(t, "https://eu.i.posthog.com", cfg.PostHogHost)
	assert.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("172.18.0.0/16"), netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("::1/128"),
	}, cfg.TrustedProxies)
}

func TestTrustedProxiesWrittenAsIPv4InIPv6(t *testing.T) {
	// A peer's address is unmapped before it is compared.
	got, err := proxies("::ffff:172.18.0.3, ::ffff:172.19.0.0/112")
	require.NoError(t, err)
	assert.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("172.18.0.3/32"), netip.MustParsePrefix("172.19.0.0/16"),
	}, got)

	_, err = proxies("::ffff:0.0.0.0/64")
	require.ErrorContains(t, err, "TRUSTED_PROXIES", "that is far more than IPv4")
}

func TestLimitsComeFromTheEnvironment(t *testing.T) {
	vars := map[string]string{
		"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache", "SESSION_TOKEN_SECRET": strings.Repeat("x", 32),
		"GITHUB_OAUTH_CLIENT_ID": "id", "GITHUB_OAUTH_CLIENT_SECRET": "secret",
	}
	cfg, err := LoadConfig(getenv(vars))
	require.NoError(t, err)
	assert.Equal(t, Limits{}.withDefaults(), cfg.Limits)

	vars["SYNC_MAX_FILE_LINES"], vars["SYNC_MAX_CITY_BUILDINGS"], vars["SYNC_MAX_CITIES_PER_USER"] = "10", "20", "3"
	vars["SYNC_WRITES_PER_MINUTE"], vars["SYNC_CITY_WRITES_PER_MINUTE"] = "4", "5"
	cfg, err = LoadConfig(getenv(vars))
	require.NoError(t, err)
	assert.Equal(t, Limits{FileLines: 10, CityLots: 20, UserCities: 3, UserWrites: 4, CityWrites: 5}, cfg.Limits)

	for _, bad := range []string{"0", "-1", "many"} {
		vars["SYNC_MAX_CITY_BUILDINGS"] = bad
		_, err = LoadConfig(getenv(vars))
		require.ErrorContains(t, err, "SYNC_MAX_CITY_BUILDINGS")
	}
}

func TestLoadConfigNamesWhatIsWrong(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"MONGODB_URI": {"REDIS_URL": "redis://cache"},
		"REDIS_URL":   {"MONGODB_URI": "mongodb://secret@db"},
		"TRUSTED_PROXIES": {
			"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache", "TRUSTED_PROXIES": "caddy",
			"SESSION_TOKEN_SECRET": strings.Repeat("x", 32),
		},
		"PORT": {"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache", "PORT": "70000"},
		"SESSION_TOKEN_SECRET": {
			"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache", "SESSION_TOKEN_SECRET": "secret-too-short",
		},
		"GITHUB_OAUTH_CLIENT": {
			"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache",
			"SESSION_TOKEN_SECRET": strings.Repeat("s", 32), "GITHUB_OAUTH_CLIENT_ID": "id",
		},
	} {
		_, err := LoadConfig(getenv(vars))
		require.ErrorContains(t, err, name)
		assert.NotContains(t, err.Error(), "secret")
	}
}

func TestTheWebsiteAddress(t *testing.T) {
	base := map[string]string{
		"MONGODB_URI": "mongodb://db", "REDIS_URL": "redis://cache", "SESSION_TOKEN_SECRET": strings.Repeat("x", 32),
		"GITHUB_OAUTH_CLIENT_ID": "id", "GITHUB_OAUTH_CLIENT_SECRET": "secret",
	}
	load := func(extra ...string) (Config, error) {
		vars := maps.Clone(base)
		for i := 0; i+1 < len(extra); i += 2 {
			vars[extra[i]] = extra[i+1]
		}
		return LoadConfig(getenv(vars))
	}
	for _, c := range []struct{ vars, want []string }{
		{nil, []string{""}},
		{[]string{"SITE_ADDRESS", "city.example.com"}, []string{"https://city.example.com"}},
		{[]string{"PUBLIC_URL", "http://localhost:8080/"}, []string{"http://localhost:8080"}},
		{[]string{"PUBLIC_URL", "https://City.example.com:443"}, []string{"https://city.example.com"}},
		{[]string{"PUBLIC_URL", "https://city.example.com:0443"}, []string{"https://city.example.com"}},
		{[]string{"PUBLIC_URL", "https://city.example.com:08443"}, []string{"https://city.example.com:8443"}},
		{[]string{"PUBLIC_URL", "http://127.0.0.1:080"}, []string{"http://127.0.0.1"}},
		{[]string{"PUBLIC_URL", "https://[2001:DB8:0:0:0:0:0:1]:443"}, []string{"https://[2001:db8::1]"}},
		{[]string{"PUBLIC_URL", "https://city.example.com:"}, []string{"https://city.example.com"}},
	} {
		cfg, err := load(c.vars...)
		require.NoError(t, err)
		assert.Equal(t, c.want[0], cfg.PublicURL, "%v", c.vars)
		assert.Equal(t, "https://github.com", cfg.GitHubURL)
	}
	for _, bad := range []string{
		"city.example.com", "ftp://city.example.com", "https://city.example.com/app", "https://u@x", "http://city.example.com",
		"https://café.example.com", "https://city.example.com:0", "https://city.example.com:70000",
		"https://[fe80::1%25eth0]", "https://a b.com", "https://%63ity.example.com",
		"https://0x7f000001", "https://127.0.0.0x1", "https://city.example.0X",
	} {
		_, err := load("PUBLIC_URL", bad)
		require.ErrorContains(t, err, "PUBLIC_URL", bad)
	}
}
