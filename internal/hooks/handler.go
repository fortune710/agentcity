package hooks

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/protocol"
)

// MaxBodyBytes bounds a hook payload.
const MaxBodyBytes = 1 << 20 // 1 MiB

// Broadcaster fans normalized events to WebSocket clients.
type Broadcaster interface {
	Broadcast(env protocol.Envelope) error
}

// MoveHintSink receives move hints before fsnotify pairing.
type MoveHintSink interface {
	HintMove(from, to string)
}

// Handler serves POST /hooks/{agent}.
type Handler struct {
	normalizer *Normalizer
	hub        Broadcaster
	moves      MoveHintSink
	cityID     string
}

// HandlerOptions configures the HTTP hook handler.
type HandlerOptions struct {
	Normalizer *Normalizer
	Hub        Broadcaster
	Moves      MoveHintSink
	CityID     string
}

// NewHandler constructs a hook HTTP handler.
func NewHandler(opts HandlerOptions) *Handler {
	return &Handler{
		normalizer: opts.Normalizer,
		hub:        opts.Hub,
		moves:      opts.Moves,
		cityID:     opts.CityID,
	}
}

// ServeHTTP handles POST /hooks/{agent}.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	log := logging.FromContext(r.Context())
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agent := agentFromPath(r.URL.Path)
	if agent == "" {
		http.NotFound(w, r)
		return
	}

	log.Info("hook.received",
		zap.String("event", "hook.received"),
		zap.String("agent", agent),
		zap.String("city_id", h.cityID),
	)

	if h.normalizer == nil || !h.normalizer.HasAgent(agent) {
		h.reject(w, r, agent, "unknown_agent", http.StatusNotFound, start)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			h.reject(w, r, agent, "body_too_large", http.StatusRequestEntityTooLarge, start)
			return
		}
		h.reject(w, r, agent, "read_error", http.StatusBadRequest, start)
		return
	}
	if !json.Valid(body) {
		h.reject(w, r, agent, "invalid_json", http.StatusBadRequest, start)
		return
	}

	events, moves, err := h.normalizer.Normalize(agent, body)
	if err != nil {
		if errors.Is(err, ErrUnknownAgent) {
			h.reject(w, r, agent, "unknown_agent", http.StatusNotFound, start)
			return
		}
		if errors.Is(err, ErrMalformedPayload) {
			h.reject(w, r, agent, "malformed_payload", http.StatusBadRequest, start)
			return
		}
		h.reject(w, r, agent, "normalize_error", http.StatusBadRequest, start)
		return
	}

	if len(events) == 0 {
		w.WriteHeader(http.StatusNoContent)
		log.Info("hook.ignored",
			zap.String("event", "hook.ignored"),
			zap.String("agent", agent),
			zap.String("city_id", h.cityID),
			zap.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return
	}

	for _, mv := range moves {
		if h.moves != nil && mv.From != "" && mv.To != "" {
			h.moves.HintMove(mv.From, mv.To)
		}
	}

	for _, ev := range events {
		payload, _ := json.Marshal(protocol.AgentEvent{
			SessionID:  ev.SessionID,
			BuildingID: ev.BuildingID,
			File:       ev.File,
			Agent:      ev.Agent,
			Tool:       ev.Tool,
			MoveTarget: ev.MoveTarget,
		})
		if h.hub != nil {
			_ = h.hub.Broadcast(protocol.Envelope{Type: ev.Type, Payload: payload})
		}
	}

	w.WriteHeader(http.StatusAccepted)
	log.Info("hook.dispatched",
		zap.String("event", "hook.dispatched"),
		zap.String("agent", agent),
		zap.String("city_id", h.cityID),
		zap.String("session_id", events[0].SessionID),
		zap.Int("event_count", len(events)),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request, agent, reason string, status int, start time.Time) {
	logging.FromContext(r.Context()).Warn("hook.rejected",
		zap.String("event", "hook.rejected"),
		zap.String("agent", agent),
		zap.String("city_id", h.cityID),
		zap.String("reason", reason),
		zap.Int("status", status),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	http.Error(w, reason, status)
}

func agentFromPath(path string) string {
	path = strings.TrimPrefix(path, "/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] != "hooks" {
		return ""
	}
	agent := strings.ToLower(strings.TrimSpace(parts[1]))
	if agent == "" || strings.Contains(agent, "/") {
		return ""
	}
	return agent
}
