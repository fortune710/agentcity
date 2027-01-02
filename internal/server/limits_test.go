package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gzipped(t *testing.T, body string) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	_, err := zw.Write([]byte(body))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return out.Bytes()
}

// post runs readJSON on body and returns the status it answered with.
func post(body []byte, contentType, encoding string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, "/v1/x", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if encoding != "" {
		req.Header.Set("Content-Encoding", encoding)
	}
	rec := httptest.NewRecorder()
	var got struct{ Name string }
	if readJSON(rec, req, &got) {
		return http.StatusOK, got.Name
	}
	return rec.Code, ""
}

func TestReadJSONTakesPlainAndGzippedBodies(t *testing.T) {
	const doc = `{"name":"shop"}`
	for _, c := range []struct {
		body        []byte
		contentType string
		encoding    string
	}{
		{[]byte(doc), "application/json", ""},
		{[]byte(doc), "application/json; charset=utf-8", "identity"},
		{gzipped(t, doc), "application/json", "gzip"},
	} {
		status, name := post(c.body, c.contentType, c.encoding)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, "shop", name)
	}
}

func TestReadJSONRefusesWhatItShouldNotTake(t *testing.T) {
	huge := `{"name":"` + strings.Repeat("a", smallBody.decoded) + `"}`
	padded := `{"name":"x"}` + strings.Repeat(" ", smallBody.decoded)
	for name, c := range map[string]struct {
		body        []byte
		contentType string
		encoding    string
		want        int
	}{
		"a bomb":             {gzipped(t, huge), "application/json", "gzip", 413},
		"padded past it":     {gzipped(t, padded), "application/json", "gzip", 413},
		"too much sent":      {[]byte(huge), "application/json", "", 413},
		"a form":             {[]byte("name=x"), "application/x-www-form-urlencoded", "", 415},
		"another encoding":   {[]byte("{}"), "application/json", "br", 415},
		"not really gzip":    {[]byte("{}"), "application/json", "gzip", 400},
		"cut off":            {gzipped(t, `{"name":"x"}`)[:12], "application/json", "gzip", 400},
		"not JSON":           {[]byte("{"), "application/json", "", 400},
		"two documents":      {[]byte("{}{}"), "application/json", "", 400},
		"something after it": {[]byte("{} x"), "application/json", "", 400},
	} {
		status, _ := post(c.body, c.contentType, c.encoding)
		assert.Equal(t, c.want, status, name)
	}
}

func TestAnUnnamedProxyIsReportedOnce(t *testing.T) {
	deps, logs, _ := cityOf(VisibilityPublic)
	deps.Limiter = &counting{}
	h := NewHandler(deps)
	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/v1/cities/"+testCityID+"/head", nil)
		req.RemoteAddr = "172.18.0.9:4000"
		req.Header.Set("X-Forwarded-For", "198.51.100.2")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	assert.Equal(t, 1, logs.FilterMessage("server.forwarded_header_ignored").Len())
}

// counting is a Limiter that notes who asked.
type counting struct {
	keys []string
	wait time.Duration
	err  error
}

func (c *counting) Allow(_ context.Context, key string) (time.Duration, error) {
	c.keys = append(c.keys, key)
	return c.wait, c.err
}

func TestTooManyRequestsAreTurnedAway(t *testing.T) {
	deps, logs, _ := cityOf(VisibilityPublic)
	deps.Limiter = &counting{wait: 1500 * time.Millisecond}
	rec := serve(NewHandler(deps), http.MethodGet, "/v1/cities/"+testCityID+"/head")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "2", rec.Header().Get("Retry-After"))
	assert.Equal(t, 1, logs.FilterMessage("ratelimit.throttled").Len())
	// Health checks are not counted.
	assert.Equal(t, http.StatusOK, serve(NewHandler(deps), http.MethodGet, "/healthz").Code)

	// Redis being down does not stop the API.
	deps.Limiter = &counting{err: errors.New("redis is down")}
	rec = serve(NewHandler(deps), http.MethodGet, "/v1/cities/"+testCityID+"/head")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, logs.FilterMessage("server.ratelimit_unavailable").Len())
}

func TestClientsAreToldApartByAddress(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16"), netip.MustParsePrefix("127.0.0.1/32")}
	address := func(remote string, forwarded ...string) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		for _, f := range forwarded {
			req.Header.Add("X-Forwarded-For", f)
		}
		return clientAddress(req, proxies)
	}
	assert.Equal(t, "203.0.113.9", address("203.0.113.9:5000"))
	// Only the proxy in front is believed, and only about the hop it saw.
	assert.Equal(t, "203.0.113.9", address("203.0.113.9:5000", "198.51.100.1"))
	assert.Equal(t, "198.51.100.2", address("172.18.0.3:5000", "spoofed, 198.51.100.2"))
	assert.Equal(t, "198.51.100.2", address("127.0.0.1:5000", "10.0.0.1", "198.51.100.2"))
	assert.Equal(t, "172.18.0.3", address("172.18.0.3:5000", "nonsense"))
	// A private address is not a proxy unless it is named as one: such a client
	// could otherwise be a new client with every request.
	assert.Equal(t, "192.168.1.20", address("192.168.1.20:5000", "198.51.100.2"))
	assert.Equal(t, "10.1.1.1", address("10.1.1.1:5000", "198.51.100.2"))
	// One household holds a whole IPv6 /64.
	assert.Equal(t, "2001:db8:1:2::", address("[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:5000"))
}
