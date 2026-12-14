package natsx

import (
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/ansig/jetstream-cdevents-sink/internal/config"
)

func TestJetStreamAndDisconnectAreSynchronized(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	client := NewClient(logger, config.NatsConfig{})

	const attempts = 500
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < attempts; i++ {
			_, _ = client.JetStream()
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < attempts; i++ {
			client.onDisconnect(nil, nil)
		}
	}()

	close(start)
	wg.Wait()
}
