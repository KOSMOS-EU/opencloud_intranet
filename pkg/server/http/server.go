package http

import (
	"context"
	"net/http"

	"github.com/rs/zerolog"
)

// Server wraps http.Server with configuration options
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

// WithHandler sets the server handler
func WithHandler(handler http.Handler) Option {
	return func(s *Server) {
		s.server.Handler = handler
	}
}

// WithLogger sets the logger
func WithLogger(logger zerolog.Logger) Option {
	return func(s *Server) {
		s.logger = logger
	}
}

// New creates a new HTTP server
func New(opts ...Option) *Server {
	s := &Server{
		server: &http.Server{},
		logger: zerolog.Nop(),
	}

	for _, opt := range opts {
		opt(s)
	}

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
