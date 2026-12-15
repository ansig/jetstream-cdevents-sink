package natsx

import (
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/ansig/jetstream-cdevents-sink/internal/config"
)

func TestContainsSubject(t *testing.T) {
	tests := []struct {
		name     string
		subjects []string
		expected string
		want     bool
	}{
		{
			name:     "configured subject is present",
			subjects: []string{"dev.cdevents.>", "dlq.>"},
			expected: "dev.cdevents.>",
			want:     true,
		},
		{
			name:     "root alone does not capture descendants",
			subjects: []string{"dev.cdevents"},
			expected: "dev.cdevents.>",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := containsSubject(tt.subjects, tt.expected); got != tt.want {
				t.Errorf("containsSubject(%v, %q) = %t, want %t", tt.subjects, tt.expected, got, tt.want)
			}
		})
	}
}

func TestReadinessRequiresConnectionAndValidatedStreams(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	client := NewClient(logger, config.NatsConfig{})

	client.setConnected(true)
	if client.IsReady() {
		t.Fatal("client became ready before stream validation")
	}

	client.setStreamsReady(true)
	if !client.IsReady() {
		t.Fatal("client did not become ready after connection and stream validation")
	}

	client.setConnected(false)
	if client.IsReady() {
		t.Fatal("client remained ready after disconnect")
	}

	client.setConnected(true)
	if !client.IsReady() {
		t.Fatal("client did not become ready after reconnect with validated streams")
	}
}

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
