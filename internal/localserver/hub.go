package localserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/coder/websocket"

	"github.com/fortune710/agentcity/internal/protocol"
)

const sendBuffer = 16

type client struct {
	send chan []byte
	conn *websocket.Conn
}

// Hub fans sequenced events out to connected WebSocket clients.
type Hub struct {
	mu       sync.Mutex
	seq      uint64
	clients  map[*client]struct{}
	snapshot protocol.CitySnapshot
	root     string
}

// NewHub constructs a hub that serves snapshot on connect.
func NewHub(snapshot protocol.CitySnapshot, root string) *Hub {
	if snapshot.Buildings == nil {
		snapshot.Buildings = []protocol.SnapshotBuilding{}
	}
	return &Hub{clients: make(map[*client]struct{}), snapshot: snapshot, root: root}
}

func (h *Hub) drop(c *client) {
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
}

func (h *Hub) encodeLocked(env protocol.Envelope) []byte {
	h.seq++
	env.Seq = h.seq
	if env.Type == protocol.TypeCitySnapshot {
		env.SnapshotSeq = h.seq
	}
	raw, _ := json.Marshal(env)
	return raw
}

// Broadcast assigns the next seq and fans the event out without blocking on slow clients.
func (h *Hub) Broadcast(env protocol.Envelope) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if env.Type == protocol.TypeCitySnapshot {
		var snapshot *protocol.CitySnapshot
		if err := json.Unmarshal(env.Payload, &snapshot); err != nil {
			return fmt.Errorf("decode city snapshot: %w", err)
		}
		if snapshot == nil {
			return fmt.Errorf("decode city snapshot: expected object")
		}
		h.snapshot = *snapshot
	}
	raw := h.encodeLocked(env)
	for c := range h.clients {
		select {
		case c.send <- raw:
		default:
			h.drop(c)
		}
	}
	return nil
}

func (h *Hub) serveWS(ctx context.Context, conn *websocket.Conn) {
	c := &client{send: make(chan []byte, sendBuffer), conn: conn}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	payload, _ := json.Marshal(h.snapshot)
	raw := h.encodeLocked(protocol.Envelope{Type: protocol.TypeCitySnapshot, Payload: payload})
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.drop(c); h.mu.Unlock() }()
	if conn.Write(ctx, websocket.MessageText, raw) != nil {
		return
	}
	go func() {
		for msg := range c.send {
			if conn.Write(ctx, websocket.MessageText, msg) != nil {
				return
			}
		}
	}()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		h.replyDiff(c, data)
	}
}

func (h *Hub) replyDiff(c *client, data []byte) {
	var env protocol.Envelope
	var req protocol.DiffRequest
	if json.Unmarshal(data, &env) != nil || env.Type != protocol.TypeDiffRequest || json.Unmarshal(env.Payload, &req) != nil {
		return
	}
	body, _ := json.Marshal(h.preview(req.BuildingID))
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	raw := h.encodeLocked(protocol.Envelope{Type: protocol.TypeDiffResponse, Payload: body})
	select {
	case c.send <- raw:
	default:
	}
}

// buildings is a copy of the current snapshot's buildings.
func (h *Hub) buildings() []protocol.SnapshotBuilding {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]protocol.SnapshotBuilding(nil), h.snapshot.Buildings...)
}

func (h *Hub) preview(buildingID string) protocol.DiffResponse {
	resp := protocol.DiffResponse{BuildingID: buildingID}
	for _, b := range h.buildings() {
		if b.ID != buildingID {
			continue
		}
		resp.Path = b.Path
		if h.root == "" || b.Path == "" {
			resp.Preview = b.Path
			return resp
		}
		body, err := os.ReadFile(filepath.Join(h.root, filepath.Clean(b.Path)))
		if err != nil {
			return resp
		}
		if len(body) > 4096 {
			body = body[:4096]
		}
		resp.Preview = string(body)
		return resp
	}
	return resp
}

func (h *Hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		h.drop(c)
		if c.conn != nil {
			_ = c.conn.Close(websocket.StatusGoingAway, "server shutdown")
		}
	}
}
