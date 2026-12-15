package natsx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ansig/jetstream-cdevents-sink/internal/config"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

var (
	errConnectionExists = errors.New("nats connection already exists")
	errNoConnection     = errors.New("no nats connection exists")
)

type Client struct {
	cfg          config.NatsConfig
	live         bool
	liveMu       sync.RWMutex
	logger       *slog.Logger
	mu           sync.RWMutex
	nc           *nats.Conn
	js           jetstream.JetStream
	jsMu         sync.Mutex
	connected    bool
	streamsReady bool
	ready        bool
	readyMu      sync.RWMutex
}

func NewClient(logger *slog.Logger, cfg config.NatsConfig) *Client {
	return &Client{
		logger: logger,
		cfg:    cfg,
	}
}

func (c *Client) Connect(ctx context.Context) error {

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.nc != nil && c.nc.Status() != nats.CLOSED {
		return errConnectionExists
	}

	opts := []nats.Option{
		nats.ReconnectHandler(c.onReconnect),
		nats.ReconnectErrHandler(c.onReconnectError),
		nats.DisconnectErrHandler(c.onDisconnect),
		nats.ClosedHandler(c.onClosed),
		nats.RetryOnFailedConnect(true),
		nats.ReconnectWait(3 * time.Second),
		nats.MaxReconnects(-1),                 // Unlimited reconnect attempts
		nats.ReconnectBufSize(5 * 1024 * 1024), // 5MB buffer
	}
	if c.cfg.Username != "" || c.cfg.Password != "" {
		opts = append(opts, nats.UserInfo(c.cfg.Username, c.cfg.Password))
	}

	connected := make(chan struct{}, 1)
	opts = append(opts, nats.ConnectHandler(func(nc *nats.Conn) {
		c.setConnected(true)
		c.logger.Info("Connected to NATS", "url", nc.ConnectedUrlRedacted())
		select {
		case connected <- struct{}{}:
		default:
		}
	}))

	nc, err := nats.Connect(c.cfg.URL, opts...)
	if err != nil {
		return err
	}

	c.setLive(true)

	select {
	case <-connected:
		c.nc = nc
		return nil
	case <-ctx.Done():
		c.setLive(false)
		nc.Close()
		return ctx.Err()
	}
}

func (c *Client) Shutdown(ctx context.Context) error {
	c.mu.RLock()
	nc := c.nc
	c.mu.RUnlock()
	if nc == nil {
		return errNoConnection
	}

	shutdownErrors := make(chan error, 1)
	go func() {
		defer close(shutdownErrors)
		c.logger.Debug("Draining NATS client connection...")
		if err := nc.Drain(); err != nil {
			shutdownErrors <- err
			return
		}
		shutdownErrors <- nil
	}()

	select {
	case err := <-shutdownErrors:
		return err
	case <-ctx.Done():
		nc.Close()
		return ctx.Err()
	}
}

func (c *Client) NatsConn() (*nats.Conn, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.nc == nil {
		return nil, errNoConnection
	}

	return c.nc, nil
}

func (c *Client) JetStream() (jetstream.JetStream, error) {
	c.jsMu.Lock()
	defer c.jsMu.Unlock()

	if c.js == nil {
		c.logger.Debug("creating new Jetstream interface")
		nc, err := c.NatsConn()
		if err != nil {
			c.logger.Error("No NATS connection exists")
			return nil, errNoConnection
		}
		js, err := jetstream.New(nc)
		if err != nil {
			c.logger.Error("Failed to create new Jetstream interface", "error", err.Error())
			return nil, err
		}
		c.js = js
	}

	return c.js, nil
}

func (c *Client) CheckStreams(ctx context.Context) error {
	js, err := c.JetStream()
	if err != nil {
		return fmt.Errorf("get JetStream client: %w", err)
	}

	streams := []config.NatsStreamConfig{
		c.cfg.Streams.CDEvents,
		c.cfg.Streams.DLQ,
	}
	for _, streamConfig := range streams {
		if streamConfig.Name == "" || streamConfig.SubjectRoot == "" {
			return errors.New("JetStream stream name and subject root must be configured")
		}

		stream, err := js.Stream(ctx, streamConfig.Name)
		if err != nil {
			return fmt.Errorf("get JetStream stream %q: %w", streamConfig.Name, err)
		}

		info, err := stream.Info(ctx)
		if err != nil {
			return fmt.Errorf("get info for JetStream stream %q: %w", streamConfig.Name, err)
		}

		expectedSubject := streamConfig.SubjectRoot + ".>"
		if !containsSubject(info.Config.Subjects, expectedSubject) {
			return fmt.Errorf(
				"JetStream stream %q is not configured for subject %q (configured subjects: %v)",
				streamConfig.Name,
				expectedSubject,
				info.Config.Subjects,
			)
		}

		c.logger.Info("JetStream stream is ready", "stream", streamConfig.Name, "subject", expectedSubject)
	}

	c.setStreamsReady(true)
	return nil
}

func containsSubject(subjects []string, expected string) bool {
	for _, subject := range subjects {
		if subject == expected {
			return true
		}
	}
	return false
}

func (c *Client) setLive(live bool) {
	c.liveMu.Lock()
	defer c.liveMu.Unlock()
	if c.live != live {
		c.live = live
		c.logger.Debug(fmt.Sprintf("NATS client liveness changed to: %t", live))
	}
}

func (c *Client) updateReadyState(update func()) {
	c.readyMu.Lock()
	previous := c.ready
	update()
	c.ready = c.connected && c.streamsReady
	ready := c.ready
	c.readyMu.Unlock()

	if previous != ready {
		c.logger.Debug(fmt.Sprintf("NATS client readiness changed to: %t", ready))
	}
}

func (c *Client) setConnected(connected bool) {
	c.updateReadyState(func() {
		c.connected = connected
	})
}

func (c *Client) setStreamsReady(ready bool) {
	c.updateReadyState(func() {
		c.streamsReady = ready
	})
}

func (c *Client) IsLive() bool {
	c.liveMu.RLock()
	defer c.liveMu.RUnlock()
	return c.live
}

func (c *Client) IsReady() bool {
	c.readyMu.RLock()
	defer c.readyMu.RUnlock()
	return c.ready
}

func (c *Client) onDisconnect(nc *nats.Conn, err error) {
	c.setConnected(false)
	c.jsMu.Lock()
	c.js = nil
	c.jsMu.Unlock()
	if err != nil {
		c.logger.Error("Disconnected from NATS instance", "error", err.Error())
	}
}

func (c *Client) onReconnect(nc *nats.Conn) {
	c.setConnected(true)
	c.logger.Info("Reconnected to NATS instance", "url", nc.ConnectedUrlRedacted())
}

func (c *Client) onReconnectError(_ *nats.Conn, err error) {
	msg := "Failed to connect to NATS instance"
	if err != nil {
		c.logger.Error(msg, "error", err.Error())
	} else {
		c.logger.Error(msg)
	}
}

func (c *Client) onClosed(_ *nats.Conn) {
	c.setConnected(false)
	c.logger.Debug("NATS connection closed")
}
