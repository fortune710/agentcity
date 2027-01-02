package main

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/auth"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

const membersCity = "cty_0123456789abcdef01234567"

// teamServer keeps one city and who was invited to it.
func teamServer(t *testing.T, home string) (url string, team map[string]string) {
	t.Helper()
	team = map[string]string{} // role by username
	list := "/v1/cities/" + membersCity + "/members"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/cities":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"cityId":"`+membersCity+`","version":1}`)
		case r.Header.Get("X-AgentCity-Command") == "members add" && r.URL.Path == list:
			zr, err := gzip.NewReader(r.Body)
			require.NoError(t, err)
			var body struct{ Username, Role string }
			require.NoError(t, json.NewDecoder(zr).Decode(&body))
			if body.Username == "nobody" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"error":{"code":"user_not_found","message":"nobody of that name has signed in"}}`)
				return
			}
			team[body.Username] = body.Role
			_, _ = io.WriteString(w, `{"userId":"usr_`+body.Username+`","username":"`+body.Username+`","role":"`+body.Role+`"}`)
		case r.Method == http.MethodGet && r.URL.Path == list:
			var members []map[string]string
			for name, role := range team {
				members = append(members, map[string]string{"userId": "usr_" + name, "username": name, "role": role})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"members": members})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, list+"/usr_"):
			delete(team, strings.TrimPrefix(r.URL.Path, list+"/usr_"))
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("AGENTCITY_SERVER", srv.URL)
	_, err := auth.NewTokenStore(filepath.Join(home, ".config", "agentcity")).Save(srv.URL,
		auth.Credential{Token: "session-1"})
	require.NoError(t, err)
	return srv.URL, team
}

func TestMembersCommand(t *testing.T) {
	isolateDaemon(t)
	home, _ := isolateAuth(t)
	root := project(t)
	url, team := teamServer(t, home)

	_, err := execute(t, "members", "add", "hubot", root)
	require.ErrorContains(t, err, "agentcity sync", "a city that was never synced has no members")
	_, err = execute(t, "sync", root)
	require.NoError(t, err)

	out, err := execute(t, "members", "list", root)
	require.NoError(t, err)
	assert.Contains(t, out, "Only you can see this city.")

	out, err = execute(t, "members", "add", "hubot", root)
	require.NoError(t, err)
	assert.Contains(t, out, "hubot can now see it")
	assert.Contains(t, out, url+"/c/"+membersCity)
	out, err = execute(t, "members", "add", "mona", root, "--role", "editor")
	require.NoError(t, err)
	assert.Contains(t, out, "mona can now see and change it")
	assert.Equal(t, map[string]string{"hubot": "viewer", "mona": "editor"}, team)

	out, err = execute(t, "members", "list", root)
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^hubot\s+viewer$`, out)
	assert.Regexp(t, `(?m)^mona\s+editor$`, out)

	out, err = execute(t, "members", "remove", "Hubot", root)
	require.NoError(t, err)
	assert.Contains(t, out, "hubot can no longer see it")
	assert.Equal(t, map[string]string{"mona": "editor"}, team)
	_, err = execute(t, "members", "remove", "hubot", root)
	require.ErrorContains(t, err, "hubot is not a member")

	_, err = execute(t, "members", "add", "nobody", root)
	require.ErrorIs(t, err, citysync.ErrNoSuchUser)
	assert.NotContains(t, err.Error(), "sync:")
	_, err = execute(t, "members", "add", "mona", root, "--role", "admin")
	require.ErrorContains(t, err, "editor or viewer")
	_, err = execute(t, "members", "add", "mona", t.TempDir())
	require.ErrorContains(t, err, "agentcity init")
}

func TestMembersAreTheOwnersToManage(t *testing.T) {
	isolateDaemon(t)
	home, _ := isolateAuth(t)
	root := project(t)
	srv := newSyncServer(t, home)
	_, err := execute(t, "sync", root)
	require.NoError(t, err)
	srv.status, srv.command = http.StatusForbidden, "members list"
	_, err = execute(t, "members", "list", root)
	require.ErrorContains(t, err, "only the owner of city")
}

func TestMembersNeedsASession(t *testing.T) {
	isolateDaemon(t)
	isolateAuth(t)
	t.Setenv("AGENTCITY_SERVER", "http://127.0.0.1:1")
	_, err := execute(t, "members", "list", project(t))
	require.ErrorIs(t, err, errSignedOut)
}
