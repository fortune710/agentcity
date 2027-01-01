package localserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/hooks"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/protocol"
)

// Preferences are local visual defaults served to the SPA.
type Preferences struct {
	Weather        string `json:"weather"`
	TimeOfDay      string `json:"timeOfDay"`
	ReducedEffects string `json:"reducedEffects"`
}

// DefaultPreferences returns the built-in visual defaults.
func DefaultPreferences() Preferences {
	return Preferences{Weather: "random", TimeOfDay: "daylight", ReducedEffects: "auto"}
}

// Normalized replaces empty or unknown values with the defaults and names the unknown fields.
func (p Preferences) Normalized() (Preferences, []string) {
	out := DefaultPreferences()
	var invalid []string
	pick := func(field, value string, target *string, allowed ...string) {
		switch {
		case value == "":
		case slices.Contains(allowed, value):
			*target = value
		default:
			invalid = append(invalid, field)
		}
	}
	pick("weather", p.Weather, &out.Weather, "random", "clear", "cloudy", "rain", "fog", "snow", "storm")
	pick("timeOfDay", p.TimeOfDay, &out.TimeOfDay, "daylight", "golden-hour", "night")
	pick("reducedEffects", p.ReducedEffects, &out.ReducedEffects, "auto", "on", "off")
	return out, invalid
}

// Options configures the local HTTP + WebSocket server.
type Options struct {
	Host          string
	Port          int
	Snapshot      protocol.CitySnapshot
	Root          string
	CityID        string
	Preferences   Preferences
	CitiesHandler http.HandlerFunc
	HookHandler   http.Handler
	MoveHints     hooks.MoveHintSink
	// Multi serves the cities added with PutCity; Snapshot, Root, CityID,
	// HookHandler and MoveHints are then unused.
	Multi bool
}

// Server is a localhost-only city server.
type Server struct {
	multi         bool
	router        *hooks.Normalizer // picks the city of a hook in multi mode
	mu            sync.RWMutex
	cities        map[string]*cityState // a single city has the ID ""
	ln            net.Listener
	http          *http.Server
	port          int
	prefs         Preferences
	citiesHandler http.HandlerFunc
	hookHandler   http.Handler
}

// Listen binds 127.0.0.1 and falls back to the next free port when needed.
func Listen(opts Options) (*Server, error) {
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	ln, port, err := bind(opts.Host, opts.Port)
	if err != nil {
		return nil, err
	}
	prefs, _ := opts.Preferences.Normalized()
	s := &Server{
		multi:         opts.Multi,
		router:        hooks.DefaultNormalizer(hooks.Options{}),
		cities:        map[string]*cityState{},
		ln:            ln,
		port:          port,
		prefs:         prefs,
		citiesHandler: opts.CitiesHandler,
		hookHandler:   opts.HookHandler,
	}
	if !opts.Multi {
		c := City{Root: opts.Root, CityID: opts.CityID, Snapshot: opts.Snapshot, Moves: opts.MoveHints}
		s.cities[""] = newCityState(c, NewHub(c.Snapshot, c.Root))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/api/preferences", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.prefs)
	})
	mux.HandleFunc("/api/cities", func(w http.ResponseWriter, r *http.Request) {
		if s.citiesHandler != nil {
			s.citiesHandler(w, r)
			return
		}
		s.handleCities(w)
	})
	mux.HandleFunc("/api/client-logs", s.handleClientLogs)
	mux.HandleFunc("/hooks/", s.handleHooks)
	mux.HandleFunc("/ws", s.handleWS)
	mux.Handle("/", spaHandler())
	handler := http.Handler(mux)
	if isLoopbackHost(opts.Host) {
		handler = onlyLocalNames(port, handler)
	}
	s.http = &http.Server{Handler: withRequestID(handler), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = s.http.Serve(ln) }()
	logging.L().Info("localserver.started",
		zap.String("event", "localserver.started"),
		zap.String("addr", s.Addr()),
		zap.Int("port", port),
	)
	return s, nil
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

// onlyLocalNames refuses requests addressed to any other name. A page on the
// web can point its own domain at 127.0.0.1 and would otherwise be able to read
// what this server holds.
func onlyLocalNames(port int, next http.Handler) http.Handler {
	number := strconv.Itoa(port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, asked, err := net.SplitHostPort(r.Host)
		if err != nil || asked != number || !isLoopbackHost(host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bind(host string, port int) (net.Listener, int, error) {
	if port == 0 {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return nil, 0, err
		}
		return ln, ln.Addr().(*net.TCPAddr).Port, nil
	}
	var last error
	for p := port; p < port+32; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			return ln, p, nil
		}
		last = err
	}
	return nil, 0, fmt.Errorf("bind %s:%d: %w", host, port, last)
}

// Addr is the bound host:port.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// URL is the http origin of the server.
func (s *Server) URL() string { return "http://" + s.Addr() }

// Broadcast sends a sequenced event to the browsers of a single-city server.
func (s *Server) Broadcast(env protocol.Envelope) error { return s.BroadcastCity("", env) }

// Close shuts down HTTP and WebSocket clients.
func (s *Server) Close() error {
	var closing sync.WaitGroup
	for _, c := range s.sortedCities() {
		closing.Add(1)
		go func() {
			defer closing.Done()
			c.hub.closeAll()
		}()
	}
	closing.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := s.http.Shutdown(ctx)
	// Shutdown closes the listener, but an explicit Close makes the port
	// reusable immediately for subsequent tests that rebind the same address.
	if s.ln != nil {
		_ = s.ln.Close()
	}
	return err
}

func (s *Server) handleHooks(w http.ResponseWriter, r *http.Request) {
	// Hooks are localhost-only; reject non-loopback remote addresses defensively.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "127.0.0.1" && host != "::1" && host != "localhost" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if s.rejectForeignOrigin(w, r) {
		return
	}
	switch {
	case s.multi:
		s.routeHook(w, r)
	case s.hookHandler != nil:
		s.hookHandler.ServeHTTP(w, r)
	default:
		s.city("").hook.ServeHTTP(w, r)
	}
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.rejectForeignOrigin(w, r) {
		return
	}
	city := s.city(r.URL.Query().Get("city"))
	if city == nil {
		http.Error(w, "unknown city", http.StatusNotFound)
		return
	}
	port := strconv.Itoa(s.port)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"127.0.0.1:" + port, "localhost:" + port},
	})
	if err != nil {
		return
	}
	logging.FromContext(r.Context()).Info("localserver.ws_connected",
		zap.String("event", "localserver.ws_connected"),
	)
	city.hub.serveWS(r.Context(), conn)
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = fmt.Sprintf("%d", time.Now().UnixNano())
		}
		w.Header().Set("X-Request-ID", id)
		ctx := logging.WithRequestID(r.Context(), id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

const clientLogBodyLimit = 64 << 10

var reservedClientLogKeys = map[string]struct{}{
	"event":        {},
	"file_content": {},
	"source":       {},
	"request_id":   {},
	"cli_version":  {},
	"level":        {},
	"ts":           {},
	"msg":          {},
	"trace_id":     {},
	"span_id":      {},
	"os":           {},
	"os_version":   {},
	"arch":         {},
	"go_version":   {},
	"user_id":      {},
}

func (s *Server) rejectForeignOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	port := strconv.Itoa(s.port)
	if origin != "" && origin != "http://127.0.0.1:"+port && origin != "http://localhost:"+port {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return true
	}
	return false
}

func (s *Server) handleClientLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.rejectForeignOrigin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, clientLogBodyLimit)
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	event, _ := payload["event"].(string)
	if event == "" {
		event = "client.log"
	}
	fields := make([]zap.Field, 0, len(payload)+1)
	fields = append(fields, zap.String("event", event))
	for k, v := range payload {
		if _, reserved := reservedClientLogKeys[k]; reserved {
			continue
		}
		fields = append(fields, zap.Any(k, v))
	}
	logging.FromContext(r.Context()).Info(event, fields...)
	w.WriteHeader(http.StatusAccepted)
}

func spaHandler() http.Handler {
	sub, err := fs.Sub(webdist, "webdist")
	if err != nil {
		return http.NotFoundHandler()
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := fs.Stat(sub, path); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}
