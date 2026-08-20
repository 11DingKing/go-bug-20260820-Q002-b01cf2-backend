package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"skillflow/internal/config"
	"skillflow/internal/logging"
	"skillflow/internal/transport/middleware"
)

type Server struct {
	httpServer *http.Server
	router     *chi.Mux
	logger     *logging.Logger
	cfg        *config.Config
	deps       *Dependencies
}

func NewServer(cfg *config.Config, deps *Dependencies, logger *logging.Logger) *Server {
	r := chi.NewRouter()
	middleware.Setup(r, logger)
	mountRoutes(r, deps, logger)
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  60 * time.Second,
	}
	return &Server{
		httpServer: srv,
		router:     r,
		logger:     logger,
		cfg:        cfg,
		deps:       deps,
	}
}

func (s *Server) ListenAndServe() error {
	s.logger.Info().Str("addr", s.httpServer.Addr).
		Msg("skillflow http server starting")
	if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http listen: %w", err)
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info().Msg("skillflow http server shutting down")
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) Handler() http.Handler {
	return s.router
}
