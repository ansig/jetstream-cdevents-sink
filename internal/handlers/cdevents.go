package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	"github.com/ansig/jetstream-cdevents-sink/internal/parser"
	"github.com/ansig/jetstream-cdevents-sink/internal/publishers"
	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/nats-io/nats.go"
)

type cdeventPublisherFactory func() (publishers.CDEventPublisher, error)

type cdeventsHandlerManager struct {
	logger           *slog.Logger
	parser           parser.Parser
	publisherFactory cdeventPublisherFactory
	dlqPublisher     publishers.JetstreamPublisher
	dlqSubject       string
}

func NewCDEventsHandlerManager(
	logger *slog.Logger,
	client *natsx.Client,
	dlqSubjectRoot string,
) *cdeventsHandlerManager {
	return &cdeventsHandlerManager{
		logger: logger,
		parser: &parser.Json{},
		publisherFactory: func() (publishers.CDEventPublisher, error) {
			conn, err := client.NatsConn()
			if err != nil {
				return nil, err
			}
			return publishers.NewCDEventJetStreamPublisher(logger, conn), nil
		},
		dlqPublisher: publishers.NewJetstreamPublisher(logger, client),
		dlqSubject:   strings.TrimSuffix(dlqSubjectRoot, ".") + ".parse-error",
	}
}

func (h *cdeventsHandlerManager) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		payload, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Unable to read request body", http.StatusBadRequest)
			return
		}

		event, err := h.parser.Parse(payload)
		if err != nil {
			if publishErr := h.publishParseError(r.Context(), r, payload, err); publishErr != nil {
				h.logger.Error("Failed to publish parse error to DLQ", "error", publishErr.Error())
				http.Error(w, "Unable to publish message to DLQ", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}

		publisher, err := h.publisherFactory()
		if err != nil {
			h.logger.Error("Failed to create CDEvent publisher", "error", err.Error())
			http.Error(w, "Unable to publish CDEvent", http.StatusInternalServerError)
			return
		}
		if err := publisher.Publish(r.Context(), event); err != nil {
			h.logger.Error("Failed to publish CDEvent", "error", err.Error())
			http.Error(w, "Unable to publish CDEvent", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusAccepted)
	})
}

func (h *cdeventsHandlerManager) publishParseError(
	ctx context.Context,
	r *http.Request,
	payload []byte,
	parseErr error,
) error {
	event := cloudevents.NewEvent()
	receivedAt := time.Now().UTC()
	event.SetID(nats.NewInbox())
	event.SetSource("jetstream-cdevents-sink/cdevents")
	event.SetType("dev.cdevents.error")
	event.SetTime(receivedAt)

	var originalPayload interface{} = string(payload)
	if json.Valid(payload) {
		originalPayload = json.RawMessage(payload)
	}
	data := struct {
		Metadata map[string]string `json:"metadata"`
		Payload  interface{}       `json:"payload"`
	}{
		Metadata: map[string]string{
			"error":        parseErr.Error(),
			"method":       r.Method,
			"path":         r.URL.Path,
			"content_type": r.Header.Get("Content-Type"),
			"received_at":  receivedAt.Format(time.RFC3339Nano),
		},
		Payload: originalPayload,
	}
	if err := event.SetData(cloudevents.ApplicationJSON, data); err != nil {
		return fmt.Errorf("set error event data: %w", err)
	}
	encoded, err := event.MarshalJSON()
	if err != nil {
		return fmt.Errorf("marshal error event: %w", err)
	}
	if err := h.dlqPublisher.Publish(ctx, h.dlqSubject, encoded); err != nil {
		return fmt.Errorf("publish error event: %w", err)
	}
	return nil
}
