package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ansig/jetstream-cdevents-sink/internal/app"
	"github.com/ansig/jetstream-cdevents-sink/internal/config"
	"github.com/ansig/jetstream-cdevents-sink/internal/health"
	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	"github.com/ansig/jetstream-cdevents-sink/internal/server"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

func run(ctx context.Context, out io.Writer, getenv func(string) string) error {

	mainContext, cancelMainCtx := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer cancelMainCtx()

	configPath := getenv("CONFIG_PATH")
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	logger := app.NewLogger(cfg.Log.Level, out)

	healthMonitor := health.NewHealthMonitor(logger)

	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	natsClient := natsx.NewClient(logger, cfg.NATS)
	healthMonitor.RegisterReadinessChecker(natsClient)

	server := server.NewServer(logger, cfg.Server, healthMonitor, reg, natsClient, cfg.NATS.Streams.DLQ.SubjectRoot)
	healthMonitor.RegisterChecker(server)
	serverErrors := server.Start()

	startupContext, cancelStartupContext := context.WithTimeout(mainContext, time.Second*30)
	defer cancelStartupContext()

	if err := natsClient.Connect(startupContext); err != nil {
		logger.Error("Failed to connect NATS client", "error", err.Error())
		shutdownContext, cancelShutdownContext := context.WithTimeout(
			context.Background(),
			time.Duration(cfg.ShutdownGracePeriod),
		)
		defer cancelShutdownContext()
		if shutdownErr := server.Shutdown(shutdownContext); shutdownErr != nil {
			logger.Error("HTTP server shutdown unsuccessful after startup failure", "error", shutdownErr.Error())
		}
		return err
	}

	if err := natsClient.CheckStreams(startupContext); err != nil {
		logger.Error("JetStream streams are not ready", "error", err.Error())
		if shutdownErr := app.GracefulShutdown(logger, cfg, server, natsClient); shutdownErr != nil {
			logger.Error("Shutdown unsuccessful after startup failure", "error", shutdownErr.Error())
		}
		return err
	}

	select {
	case err := <-serverErrors:
		logger.Error("Server crashed", "error", err.Error())
		return err
	case <-mainContext.Done():
		logger.Info("Received shutdown signal")
		if err := app.GracefulShutdown(logger, cfg, server, natsClient); err != nil {
			return err
		}
	}

	logger.Info("Shutdown complete, program exit")

	return nil
}

func main() {
	ctx := context.Background()
	if err := run(ctx, os.Stdout, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}
