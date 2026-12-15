package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/ansig/jetstream-cdevents-sink/internal/config"
	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	"github.com/ansig/jetstream-cdevents-sink/internal/server"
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

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.ShutdownGracePeriod))
	defer cancel()

	serverErr := server.Shutdown(ctx)
	if serverErr != nil {
		logger.Error("Server shutdown unsuccessful", "error", serverErr.Error())
	}

	natsErr := natsClient.Shutdown(ctx)
	if natsErr != nil {
		logger.Error("NATS client shutdown unsuccessful", "error", natsErr.Error())
	}

	if err := errors.Join(serverErr, natsErr); err != nil {
		logger.Error("Graceful shutdown unsuccessful", "error", err.Error())
		return err
	}

	logger.Debug("Graceful shutdown completed successfully")

	return nil
}
