package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/ansig/jetstream-cdevents-sink/internal/config"
	"github.com/ansig/jetstream-cdevents-sink/internal/health"
	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	"github.com/ansig/jetstream-cdevents-sink/internal/routes"
	"github.com/prometheus/client_golang/prometheus"
)

type Server struct {
	cfg        config.ServerConfig
	httpServer *http.Server
	live       bool
	liveMu     sync.RWMutex
	logger     *slog.Logger
	ready      bool
	readyMu    sync.RWMutex
	serverMu   sync.RWMutex
}

func NewServer(
	logger *slog.Logger,
	cfg config.ServerConfig,
	healthChecker health.HealthChecker,
	promReg *prometheus.Registry,
	natsClient *natsx.Client,
	dlqSubjectRoot string,
) *Server {
	mux := http.NewServeMux()

	routes.AddCommonRoutes(
		logger,
		mux,
		healthChecker,
		promReg,
		natsClient,
		dlqSubjectRoot)

	server := &Server{
		cfg:    cfg,
		logger: logger,
	}

	server.httpServer = &http.Server{
		Addr:         net.JoinHostPort(server.cfg.Host, strconv.Itoa(server.cfg.Port)),
		Handler:      mux,
		ReadTimeout:  time.Duration(server.cfg.ReadTimeout),
		WriteTimeout: time.Duration(server.cfg.WriteTimeout),
		IdleTimeout:  time.Duration(server.cfg.IdleTimeout),
	}
	return server
}

func (s *Server) setLive(live bool) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	if s.live != live {
		s.live = live
		s.logger.Debug(fmt.Sprintf("Server liveness changed to: %t", live))
	}
}

func (s *Server) setReady(ready bool) {
	s.readyMu.Lock()
	defer s.readyMu.Unlock()
	if s.ready != ready {
		s.ready = ready
		s.logger.Debug(fmt.Sprintf("Server readiness changed to: %t", ready))
	}
}

func (s *Server) IsLive() bool {
	s.liveMu.RLock()
	defer s.liveMu.RUnlock()
	return s.live
}

func (s *Server) IsReady() bool {
	s.readyMu.RLock()
	defer s.readyMu.RUnlock()
	return s.ready
}

func (s *Server) Start() <-chan error {

	s.serverMu.Lock()
	defer s.serverMu.Unlock()

	errors := make(chan error, 1)

	s.setLive(true)
	s.setReady(true)

	go func() {
		defer close(errors)
		s.logger.Info("Server listen and serve", "addr", s.httpServer.Addr)
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.setLive(false)
			errors <- err
		}
	}()

	return errors
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.serverMu.Lock()
	defer s.serverMu.Unlock()
	s.setReady(false)
	return s.httpServer.Shutdown(ctx)
}
