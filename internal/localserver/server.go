package localserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/fortune710/agentcity/internal/protocol"
)

// Preferences are local visual defaults served to the SPA.
type Preferences struct {
	Weather        string `json:"weather"`
	TimeOfDay      string `json:"timeOfDay"`
	ReducedEffects string `json:"reducedEffects"`
}

// DefaultPreferences returns the Phase 1 visual defaults.
func DefaultPreferences() Preferences {
	return Preferences{Weather: "random", TimeOfDay: "daylight", ReducedEffects: "auto"}
}

// Options configures the local HTTP + WebSocket server.
type Options struct {
	Host          string
	Port          int
	Snapshot      protocol.CitySnapshot
	Root          string
	Preferences   Preferences
	CitiesHandler http.HandlerFunc
}

// Server is a localhost-only city server.
type Server struct {
	hub           *Hub
	ln            net.Listener
	http          *http.Server
	port          int
	prefs         Preferences
	citiesHandler http.HandlerFunc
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
	prefs := opts.Preferences
	if prefs.Weather == "" {
		prefs = DefaultPreferences()
	}
	s := &Server{
		hub:           NewHub(opts.Snapshot, opts.Root),
		ln:            ln,
		port:          port,
		prefs:         prefs,
		citiesHandler: opts.CitiesHandler,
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
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	})
	mux.HandleFunc("/ws", s.handleWS)
	mux.Handle("/", spaHandler())
	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = s.http.Serve(ln) }()
	return s, nil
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

// Broadcast sends a sequenced event to all connected browsers.
func (s *Server) Broadcast(env protocol.Envelope) error { return s.hub.Broadcast(env) }

// Close shuts down HTTP and WebSocket clients.
func (s *Server) Close() error {
	s.hub.closeAll()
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

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	port := strconv.Itoa(s.port)
	if origin != "" && origin != "http://127.0.0.1:"+port && origin != "http://localhost:"+port {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"127.0.0.1:" + port, "localhost:" + port},
	})
	if err != nil {
		return
	}
	s.hub.serveWS(r.Context(), conn)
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
