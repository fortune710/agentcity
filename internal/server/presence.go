package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// Presence is who is looking at a city now. It lives in memory and passes
// between servers through Redis, and none of it is stored.
const (
	presenceChannel = "agentcity:presence:" // followed by the city's id

	stateType  = "presence.state"
	leaveType  = "presence.leave"
	helloType  = "presence.hello" // between servers: someone arrived, say who is there
	updateType = "presence.update"

	// A teammate's state is repeated this often, so that one who is not heard
	// from can be taken to have left.
	presenceHeartbeat = 10 * time.Second
	// At most this often is one teammate's state passed on; the newest wins.
	presenceInterval = 50 * time.Millisecond

	maxSessionsPerUser = 10 // open at once in one city on one server
	maxUpdateBytes     = 1024
	maxCoordinate      = 1e6
	presenceWrite      = 5 * time.Second
	presenceQueue      = 64 // messages a slow reader may fall behind by
)

var focusPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{0,64}$`)

type presencePos struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

type presenceMessage struct {
	Type              string       `json:"type"`
	SessionID         string       `json:"sessionId"`
	UserID            string       `json:"userId,omitempty"`
	Username          string       `json:"username,omitempty"`
	AvatarURL         string       `json:"avatarUrl,omitempty"`
	Pos               *presencePos `json:"pos,omitempty"`
	FocusedBuildingID string       `json:"focusedBuildingId,omitempty"`
}

// peer is one connection to a city.
type peer struct {
	send    chan []byte
	changed chan struct{} // holds one: there is something new to say

	mu    sync.Mutex
	state presenceMessage
}

func (p *peer) current() presenceMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *peer) poke() {
	select {
	case p.changed <- struct{}{}:
	default:
	}
}

// PresenceHub holds the connections of one server.
type PresenceHub struct {
	redis     *redis.Client
	sub       *redis.PubSub
	heartbeat time.Duration

	ctx   context.Context // ends when the hub closes
	stop  context.CancelFunc
	wg    sync.WaitGroup
	mu    sync.Mutex
	rooms map[string]map[*peer]struct{} // by city
}

// NewPresenceHub listens to every city's channel, which is one subscription for
// the life of the server.
func NewPresenceHub(ctx context.Context, client *redis.Client, log *zap.Logger) (*PresenceHub, error) {
	sub := client.PSubscribe(ctx, presenceChannel+"*")
	if _, err := sub.Receive(ctx); err != nil {
		_ = sub.Close()
		return nil, fmt.Errorf("subscribe to presence: %w", err)
	}
	h := &PresenceHub{redis: client, sub: sub, heartbeat: presenceHeartbeat, rooms: map[string]map[*peer]struct{}{}}
	h.ctx, h.stop = context.WithCancel(context.Background())
	h.wg.Add(1)
	go h.dispatch(log, sub.Channel(redis.WithChannelSize(1024)))
	return h, nil
}

// Close ends every connection and waits for their goroutines.
func (h *PresenceHub) Close() {
	h.mu.Lock()
	h.stop()
	h.mu.Unlock()
	_ = h.sub.Close()
	h.wg.Wait()
}

// dispatch hands what other connections say to those of this server.
func (h *PresenceHub) dispatch(log *zap.Logger, messages <-chan *redis.Message) {
	defer h.wg.Done()
	for raw := range messages {
		var m presenceMessage
		if err := json.Unmarshal([]byte(raw.Payload), &m); err != nil {
			log.Warn("presence.bad_message", zap.String("event", "presence.bad_message"), zap.Error(err))
			continue
		}
		h.mu.Lock()
		for p := range h.rooms[strings.TrimPrefix(raw.Channel, presenceChannel)] {
			switch {
			case p.current().SessionID == m.SessionID:
			case m.Type == helloType:
				p.poke()
			default:
				select {
				case p.send <- []byte(raw.Payload):
				default: // it will be said again
				}
			}
		}
		h.mu.Unlock()
	}
}

func (h *PresenceHub) publish(ctx context.Context, cityID string, m presenceMessage) {
	ctx, cancel := context.WithTimeout(ctx, presenceWrite)
	defer cancel()
	payload, err := json.Marshal(m)
	if err == nil {
		err = h.redis.Publish(ctx, presenceChannel+cityID, payload).Err()
	}
	if err != nil {
		logging.FromContext(ctx).Warn("presence.publish_failed",
			zap.String("event", "presence.publish_failed"), zap.Error(err))
	}
}

var (
	errHubClosed    = errors.New("the server is shutting down")
	errTooManyPeers = errors.New("too many connections to this city")
)

// join puts p in a city's room, and counts its goroutine.
func (h *PresenceHub) join(cityID string, p *peer) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil {
		return errHubClosed
	}
	open := 0
	for other := range h.rooms[cityID] {
		if other.current().UserID == p.state.UserID {
			open++
		}
	}
	if open >= maxSessionsPerUser {
		return errTooManyPeers
	}
	if h.rooms[cityID] == nil {
		h.rooms[cityID] = map[*peer]struct{}{}
	}
	h.rooms[cityID][p] = struct{}{}
	h.wg.Add(1)
	return nil
}

func (h *PresenceHub) leave(cityID string, p *peer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.rooms[cityID], p)
	if len(h.rooms[cityID]) == 0 {
		delete(h.rooms, cityID)
	}
}

// visit is one teammate's time in a city.
type visit struct {
	cityID  string
	role    string
	conn    *websocket.Conn
	allowed func(context.Context) bool // whether they may still be there
	peer    *peer
}

// serve runs a connection until either side ends it.
func (h *PresenceHub) serve(ctx context.Context, v visit) {
	start := time.Now()
	me := v.peer.current()
	log := logging.FromContext(ctx).With(zap.String("session_id", me.SessionID),
		zap.String("user_id", me.UserID), zap.String("member_role", v.role))
	ctx = logging.IntoContext(ctx, log)
	switch err := h.join(v.cityID, v.peer); {
	case errors.Is(err, errHubClosed):
		_ = v.conn.Close(websocket.StatusGoingAway, err.Error())
		return
	case err != nil:
		_ = v.conn.Close(websocket.StatusTryAgainLater, err.Error())
		return
	}
	defer h.wg.Done()
	log.Info("presence.ws_connected", zap.String("event", "presence.ws_connected"))

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopClosing := context.AfterFunc(h.ctx, func() {
		_ = v.conn.Close(websocket.StatusGoingAway, errHubClosed.Error())
	})
	defer stopClosing()
	var running sync.WaitGroup
	running.Add(3)
	go func() { defer running.Done(); h.speak(ctx, v.cityID, v.peer) }()
	go func() { defer running.Done(); h.watch(ctx, v) }()
	go func() { defer running.Done(); writeAll(ctx, v.conn, v.peer.send) }()
	h.publish(ctx, v.cityID, presenceMessage{Type: helloType, SessionID: me.SessionID})
	v.peer.poke() // say that we are here

	listen(ctx, v.conn, v.peer)

	h.leave(v.cityID, v.peer)
	cancel()
	running.Wait() // so that nothing says we are here after we say we left
	_ = v.conn.CloseNow()
	h.publish(context.WithoutCancel(ctx), v.cityID,
		presenceMessage{Type: leaveType, SessionID: me.SessionID, UserID: me.UserID})
	log.Info("presence.ws_disconnected", zap.String("event", "presence.ws_disconnected"),
		zap.String("building_id", v.peer.current().FocusedBuildingID),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()))
}

// speak passes on what a teammate is doing whenever there is something to say.
func (h *PresenceHub) speak(ctx context.Context, cityID string, p *peer) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.changed:
		}
		state := p.current()
		h.publish(ctx, cityID, state)
		logging.FromContext(ctx).Debug("presence.redis_broadcast",
			zap.String("event", "presence.redis_broadcast"), zap.String("building_id", state.FocusedBuildingID))
		select {
		case <-ctx.Done():
			return
		case <-time.After(presenceInterval):
		}
	}
}

// watch checks now and then that a teammate is still there and still may be,
// and then has them say so again.
func (h *PresenceHub) watch(ctx context.Context, v visit) {
	beat := time.NewTicker(h.heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-beat.C:
		}
		if !v.allowed(ctx) {
			_ = v.conn.Close(websocket.StatusPolicyViolation, "you may no longer see this city")
			return
		}
		ping, cancel := context.WithTimeout(ctx, presenceWrite)
		err := v.conn.Ping(ping)
		cancel()
		if err != nil {
			_ = v.conn.CloseNow()
			return
		}
		v.peer.poke()
	}
}

func writeAll(ctx context.Context, conn *websocket.Conn, messages <-chan []byte) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-messages:
			writing, cancel := context.WithTimeout(ctx, presenceWrite)
			err := conn.Write(writing, websocket.MessageText, m)
			cancel()
			if err != nil {
				return // the library has closed the connection
			}
		}
	}
}

// listen takes a teammate's updates until the connection ends. An update that
// makes no sense is passed over.
func listen(ctx context.Context, conn *websocket.Conn, p *peer) {
	conn.SetReadLimit(maxUpdateBytes)
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var update presenceMessage
		if json.Unmarshal(data, &update) != nil || update.Type != updateType ||
			!focusPattern.MatchString(update.FocusedBuildingID) || !inCity(update.Pos) {
			continue
		}
		p.mu.Lock()
		p.state.Pos, p.state.FocusedBuildingID = update.Pos, update.FocusedBuildingID
		p.mu.Unlock()
		p.poke()
	}
}

func inCity(pos *presencePos) bool {
	return pos == nil || (math.Abs(pos.X) <= maxCoordinate && math.Abs(pos.Z) <= maxCoordinate)
}

// presence connects a member to the others looking at a city.
func presence(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, u *User) {
		// A browser sends its cookie with a WebSocket that any site opens, and
		// names that site. Reading a city is a GET, which visitor lets through.
		if r.Header.Get("Authorization") == "" && r.Header.Get("Origin") != d.PublicURL {
			failSignIn(w, r, errCrossSite)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // checked above
		if err != nil {
			return // Accept has answered
		}
		d.Presence.serve(r.Context(), visit{
			cityID: c.ID, role: roleOf(c, u), conn: conn,
			allowed: func(ctx context.Context) bool { return d.stillMember(r.WithContext(ctx), c.ID) },
			peer: &peer{
				send: make(chan []byte, presenceQueue), changed: make(chan struct{}, 1),
				state: presenceMessage{
					Type: stateType, SessionID: randomHex(8),
					UserID: u.ID, Username: u.Username, AvatarURL: u.AvatarURL,
				},
			},
		})
	}
}

// stillMember repeats the checks of a connection that is still open, since a
// session can end and a member can be removed. A database that cannot answer
// does not end it: the next check will.
func (d Deps) stillMember(r *http.Request, cityID string) bool {
	user, err := d.signedIn(r)
	var city *City
	if err == nil {
		city, err = d.Cities.City(r.Context(), cityID)
	}
	switch {
	case errors.Is(err, errBadToken), errors.Is(err, errCrossSite), errors.Is(err, ErrNotFound):
		return false
	case err != nil:
		return true
	}
	return refusal(city, user, memberAccess) == ""
}
