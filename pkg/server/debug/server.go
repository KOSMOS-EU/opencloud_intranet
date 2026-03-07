package debug

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/rs/zerolog"
)

// Server provides health check and debug endpoints
type Server struct {
	server *http.Server
	logger zerolog.Logger
}

// Option configures a Server
type Option func(*Server)

// WithAddr sets the server address
func WithAddr(addr string) Option {
	return func(s *Server) {
		s.server.Addr = addr
	}
}

// WithLogger sets the logger
func WithLogger(logger zerolog.Logger) Option {
	return func(s *Server) {
		s.logger = logger
	}
}

// New creates a new debug server
func New(opts ...Option) *Server {
	mux := http.NewServeMux()

	s := &Server{
		server: &http.Server{
			Handler: mux,
		},
		logger: zerolog.Nop(),
	}

	for _, opt := range opts {
		opt(s)
	}

	// Register endpoints
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/readyz", s.handleReadyz)

	return s
}

// ListenAndServe starts the server
func (s *Server) ListenAndServe() error {
	return s.server.ListenAndServe()
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
