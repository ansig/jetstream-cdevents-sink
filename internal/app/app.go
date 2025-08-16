package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/ansig/jetstream-cdevents-sink/internal/config"
	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	"github.com/ansig/jetstream-cdevents-sink/internal/server"
	"golang.org/x/sync/errgroup"
)

func NewLogger(level string, out io.Writer) *slog.Logger {
	var programLevel = new(slog.LevelVar)
	logger := slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: programLevel}))

	switch strings.ToLower(level) {
	case "debug":
		programLevel.Set(slog.LevelDebug)
	case "info":
		programLevel.Set(slog.LevelInfo)
	case "error":
		programLevel.Set(slog.LevelError)
	case "warn":
		programLevel.Set(slog.LevelWarn)
	default:
		logger.Warn(fmt.Sprintf("Unknown log level: %s (using default: %s)", level, programLevel.Level()))
	}

	return logger
}

func GracefulShutdown(logger *slog.Logger, cfg *config.Config, server *server.Server, natsClient *natsx.Client) error {

	logger.Debug("Initiating graceful shutdown...")

	g, ctx := errgroup.WithContext(context.Background())
	ctx, cancel := context.WithTimeout(ctx, cfg.ShutdownGracePeriod)
	defer cancel()

	g.Go(func() error {
		if err := natsClient.Shutdown(ctx); err != nil {
			logger.Error("NATS client shutdown unsuccessful", "error", err.Error())
			return err
		}
		return nil
	})

	g.Go(func() error {
		if err := server.Shutdown(ctx); err != nil {
			logger.Error("Server shutdown unsuccessful", "error", err.Error())
			return err
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		logger.Error("Graceful shutdown unsuccessful", "error", err.Error())
		return err
	}

	logger.Debug("Graceful shutdown completed successfully")

	return nil
}
