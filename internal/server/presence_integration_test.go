//go:build integration

package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const website = "https://city.example.com"

// presenceAPI is two servers sharing one database and one Redis, with a city of
// the owner's that the editor and viewer are members of.
type presenceAPI struct {
	*syncAPI
	city    string
	servers [2]string
	hubs    [2]*PresenceHub
	logs    *observer.ObservedLogs
}

func newPresenceAPI(t *testing.T) *presenceAPI {
	t.Helper()
	opts, err := redis.ParseURL(redisURL)
	require.NoError(t, err)
	client := redis.NewClient(opts)
	t.Cleanup(func() { _ = client.Close() })
	base := newSyncAPI(t)
	core, logs := observer.New(zap.DebugLevel)
	api := &presenceAPI{syncAPI: base, city: share(t, base), logs: logs}
	for i := range api.servers {
		hub, err := NewPresenceHub(context.Background(), client, zap.New(core))
		require.NoError(t, err)
		hub.heartbeat = 100 * time.Millisecond
		srv := httptest.NewServer(NewHandler(Deps{
			Log: zap.New(core), Users: base.store, Cities: base.store, Sync: base.store, Presence: hub,
			Limiter: openLimiter{}, SessionSecret: []byte(strings.Repeat("s", 32)), PublicURL: website,
		}))
		api.servers[i], api.hubs[i] = srv.URL, hub
		t.Cleanup(srv.Close)
		t.Cleanup(hub.Close) // runs first, ending the connections
	}
	return api
}

// dial opens the city's presence socket on one of the servers.
func (a *presenceAPI) dial(server int, header http.Header) (*websocket.Conn, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, res, err := websocket.Dial(ctx, a.servers[server]+"/v1/cities/"+a.city+"/ws",
		&websocket.DialOptions{HTTPHeader: header})
	status := 0
	if res != nil {
		status = res.StatusCode
		if res.Body != nil {
			_ = res.Body.Close()
		}
	}
	return conn, status, err
}

func (a *presenceAPI) join(t *testing.T, server int, token string) *websocket.Conn {
	t.Helper()
	conn, _, err := a.dial(server, http.Header{"Authorization": {"Bearer " + token}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// drain keeps a connection read, as a browser does, so that it answers pings.
func drain(conn *websocket.Conn) {
	go func() {
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()
}

// next reads until a message satisfies want.
func next(t *testing.T, conn *websocket.Conn, want func(presenceMessage) bool) presenceMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		var m presenceMessage
		require.NoError(t, wsjson.Read(ctx, conn, &m))
		if want(m) {
			return m
		}
	}
}

func from(username, kind string) func(presenceMessage) bool {
	return func(m presenceMessage) bool { return m.Username == username && m.Type == kind }
}

func say(t *testing.T, conn *websocket.Conn, message string) {
	t.Helper()
	require.NoError(t, conn.Write(context.Background(), websocket.MessageText, []byte(message)))
}

func TestTeammatesSeeEachOtherAcrossServers(t *testing.T) {
	api := newPresenceAPI(t)
	// Presence is nobody's business but the people looking: nothing is stored.
	require.NoError(t, api.store.db.RunCommand(context.Background(), bson.D{{Key: "profile", Value: 2}}).Err())
	owner := api.join(t, 0, "owner")
	editor := api.join(t, 1, "editor")

	seen := next(t, owner, from("editor", "presence.state"))
	assert.Equal(t, api.users["editor"].ID, seen.UserID)
	assert.NotEmpty(t, seen.SessionID)
	assert.Nil(t, seen.Pos)
	next(t, editor, from("owner", "presence.state")) // who was there before
	drain(editor)

	say(t, editor, `{"type":"presence.update","pos":{"x":4.5,"z":-2},"focusedBuildingId":"b_0123ab"}`)
	moved := next(t, owner, func(m presenceMessage) bool { return m.Username == "editor" && m.Pos != nil })
	assert.Equal(t, presencePos{X: 4.5, Z: -2}, *moved.Pos)
	assert.Equal(t, "b_0123ab", moved.FocusedBuildingID)
	say(t, editor, `{"type":"presence.update","focusedBuildingId":"../../etc/passwd"}`)
	say(t, editor, `{"type":"something.new"}`)
	say(t, editor, `{"type":"presence.update","pos":{"x":1,"z":1}}`)
	moved = next(t, owner, func(m presenceMessage) bool { return m.Pos != nil && m.Pos.X == 1 })
	assert.Empty(t, moved.FocusedBuildingID)

	require.NoError(t, editor.Close(websocket.StatusNormalClosure, ""))
	left := next(t, owner, func(m presenceMessage) bool { return m.Type == "presence.leave" })
	assert.Equal(t, seen.SessionID, left.SessionID)

	written, err := api.store.db.Collection("system.profile").CountDocuments(context.Background(),
		bson.M{"op": bson.M{"$in": bson.A{"insert", "update", "remove"}}})
	require.NoError(t, err)
	assert.Zero(t, written)

	require.Eventually(t, func() bool { return api.logs.FilterMessage("presence.ws_disconnected").Len() == 1 },
		5*time.Second, 20*time.Millisecond)
	for _, event := range []string{"presence.ws_connected", "presence.redis_broadcast", "presence.ws_disconnected"} {
		entries := api.logs.FilterMessage(event).FilterFieldKey("session_id").All()
		require.NotEmpty(t, entries, event)
		fields := entries[len(entries)-1].ContextMap()
		for _, key := range []string{"request_id", "user_id", "city_id", "member_role"} {
			assert.NotEmpty(t, fields[key], "%s %s", event, key)
		}
	}
	assert.Contains(t, api.logs.FilterMessage("presence.ws_disconnected").All()[0].ContextMap(), "duration_ms")
}

func TestPresenceIsForMembers(t *testing.T) {
	api := newPresenceAPI(t)
	require.NoError(t, api.store.SetVisibility(context.Background(), api.city, VisibilityPublic))
	bearer := func(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }
	require.NoError(t, api.store.AddWebSession(context.Background(), api.users["owner"].ID,
		HashToken([]byte(strings.Repeat("s", 32)), "browser"), time.Now().Add(time.Hour)))
	cookie := func(origin string) http.Header {
		return http.Header{"Cookie": {"__Host-" + sessionCookie + "=browser"}, "Origin": {origin}}
	}
	for name, c := range map[string]struct {
		header http.Header
		want   int
	}{
		"anonymous":                    {http.Header{}, http.StatusUnauthorized},
		"a bad token":                  {bearer("nonsense"), http.StatusUnauthorized},
		"a stranger, even when public": {bearer("stranger"), http.StatusForbidden},
		"another site's page":          {cookie("https://evil.example.com"), http.StatusForbidden},
		"a browser without an origin":  {cookie(""), http.StatusForbidden},
	} {
		_, status, err := api.dial(0, c.header)
		assert.Error(t, err, name)
		assert.Equal(t, c.want, status, name)
	}
	for name, header := range map[string]http.Header{"the website": cookie(website), "a viewer": bearer("viewer")} {
		conn, _, err := api.dial(0, header)
		require.NoError(t, err, name)
		_ = conn.CloseNow()
	}
}

// closedWith reads until the server closes the connection.
func closedWith(t *testing.T, conn *websocket.Conn) websocket.StatusCode {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			require.NoError(t, ctx.Err(), "the connection stayed open")
			return websocket.CloseStatus(err)
		}
	}
}

func TestPresenceEndsWithAccess(t *testing.T) {
	api := newPresenceAPI(t)
	owner := api.join(t, 0, "owner")
	viewer := api.join(t, 1, "viewer")
	next(t, owner, from("viewer", "presence.state"))

	require.NoError(t, api.store.RemoveMember(context.Background(), api.city, api.users["viewer"].ID))
	assert.Equal(t, websocket.StatusPolicyViolation, closedWith(t, viewer))
	next(t, owner, func(m presenceMessage) bool { return m.Type == "presence.leave" })
}

func TestTeammatesWhoAreStillThereSayAgain(t *testing.T) {
	api := newPresenceAPI(t)
	owner := api.join(t, 0, "owner")
	drain(api.join(t, 1, "editor"))
	// Without a word from the editor, whose silence would otherwise look like leaving.
	for range 3 {
		next(t, owner, from("editor", "presence.state"))
	}
}

func TestOneUserCannotHoldEveryConnection(t *testing.T) {
	api := newPresenceAPI(t)
	for range maxSessionsPerUser {
		api.join(t, 0, "editor")
	}
	assert.Equal(t, websocket.StatusTryAgainLater, closedWith(t, api.join(t, 0, "editor")))
}

func TestClosingTheHubEndsEveryConnection(t *testing.T) {
	api := newPresenceAPI(t)
	owner := api.join(t, 0, "owner")
	gone := api.join(t, 0, "editor")
	next(t, owner, from("editor", "presence.state"))
	require.NoError(t, gone.CloseNow()) // no goodbye
	next(t, owner, func(m presenceMessage) bool { return m.Type == "presence.leave" })

	status := make(chan websocket.StatusCode, 1)
	go func() { status <- closedWith(t, owner) }()
	api.hubs[0].Close() // returns only once every goroutine of the hub has
	assert.Equal(t, websocket.StatusGoingAway, <-status)
	assert.Empty(t, api.hubs[0].rooms)
	assert.Equal(t, websocket.StatusGoingAway, closedWith(t, api.join(t, 0, "owner")))
}
