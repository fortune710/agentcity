package citysync

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeRemote(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/org/repo.git":                   "https://github.com/org/repo",
		"https://user:pa55@github.com/org/repo.git/":        "https://github.com/org/repo",
		"https://x-access-token:ghs_secret@GitHub.com/o/r":  "https://github.com/o/r",
		"git@github.com:org/repo.git":                       "https://github.com/org/repo",
		"github.com:org/repo":                               "https://github.com/org/repo",
		"ssh://git@github.com:22/org/repo.git":              "https://github.com/org/repo",
		"git://github.com/org/repo":                         "https://github.com/org/repo",
		"http://git.corp.example:8443/team/sub/repo.git":    "https://git.corp.example:8443/team/sub/repo",
		"https://github.com:443/org/repo?token=secret#frag": "https://github.com/org/repo",
		"  https://github.com/org/repo  \n":                 "https://github.com/org/repo",
		"https://dev.azure.com/org/My%20Project/_git/repo":  "https://dev.azure.com/org/My%20Project/_git/repo",
		"https://github.com/org/repo/.git":                  "https://github.com/org/repo",
	} {
		got := NormalizeRemote(raw)
		if assert.NotNil(t, got, raw) {
			assert.Equal(t, want, *got, raw)
		}
	}
	// A path on this machine says what is on it, so it is not shared.
	for _, raw := range []string{
		"", "   ", "/home/me/repo", "../repo", "repo", "./a:b", `C:\code\repo`, "C:/code/repo",
		"file:///home/me/repo", "https://github.com", "git@github.com:", "https:///org/repo",
		"https://github.com/org/../../etc", "ext::sh -c id", "https://github.com/a b", "https://[::1]/org/repo",
		"https://github.com/org/%zz",
		"ssh://me@localhost/home/me/secret.git", "me@localhost:secret", "http://127.0.0.1:3000/org/repo",
		"https://box.localhost/org/repo", "git://0.0.0.0/org/repo", "https://LOCALHOST./org/repo",
	} {
		assert.Nil(t, NormalizeRemote(raw), raw)
	}
}

func FuzzNormalizeRemoteURL(f *testing.F) {
	for _, seed := range []string{
		"git@github.com:org/repo.git", "https://u:p@github.com/o/r.git.git", "ssh://a@b:1/c?d#e",
		"x:y", "https://h/%2e%2e/x", "https://a@b@c/d", "h.example:@secret/x",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got := NormalizeRemote(raw)
		if got == nil {
			return
		}
		u, err := url.Parse(*got)
		require.NoError(t, err, *got)
		require.Equal(t, "https", u.Scheme)
		require.Nil(t, u.User, *got)
		require.Empty(t, u.RawQuery+u.Fragment, *got)
		require.False(t, strings.HasSuffix(*got, ".git") || strings.HasSuffix(*got, "/"), *got)
		again := NormalizeRemote(*got)
		require.NotNil(t, again, *got)
		require.Equal(t, *got, *again)
	})
}
