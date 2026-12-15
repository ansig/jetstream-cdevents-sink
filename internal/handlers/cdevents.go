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
	"github.com/ansig/jetstream-cdevents-sink/internal/translator"
	cdevents "github.com/cdevents/sdk-go/pkg/api"
	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/nats-io/nats.go"
)

type cdeventPublisherFactory func() (publishers.CDEventPublisher, error)
type requestParser func(*http.Request, []byte) (cdevents.CDEvent, error)

type cdeventsHandlerManager struct {
	logger           *slog.Logger
	parse            requestParser
	publisherFactory cdeventPublisherFactory
	dlqPublisher     publishers.JetstreamPublisher
	dlqSubject       string
	errorSource      string
}

func NewCDEventsHandlerManager(
	logger *slog.Logger,
	client *natsx.Client,
	dlqSubjectRoot string,
) *cdeventsHandlerManager {
	jsonParser := &parser.Json{}
	return newCDEventsHandlerManager(
		logger,
		client,
		dlqSubjectRoot,
		"jetstream-cdevents-sink/cdevents",
		func(_ *http.Request, payload []byte) (cdevents.CDEvent, error) {
			return jsonParser.Parse(payload)
		},
	)
}

func NewGiteaWebhookHandlerManager(
	logger *slog.Logger,
	client *natsx.Client,
	dlqSubjectRoot string,
) *cdeventsHandlerManager {
	return newCDEventsHandlerManager(
		logger,
		client,
		dlqSubjectRoot,
		"jetstream-cdevents-sink/webhook/gitea",
		func(r *http.Request, payload []byte) (cdevents.CDEvent, error) {
			return (&translator.Gitea{EventType: r.Header.Get("X-Gitea-Event")}).Parse(payload)
		},
	)
}

func newCDEventsHandlerManager(
	logger *slog.Logger,
	client *natsx.Client,
	dlqSubjectRoot string,
	errorSource string,
	parse requestParser,
) *cdeventsHandlerManager {
	return &cdeventsHandlerManager{
		logger: logger,
		parse:  parse,
		publisherFactory: func() (publishers.CDEventPublisher, error) {
			conn, err := client.NatsConn()
			if err != nil {
				return nil, err
			}
			return publishers.NewCDEventJetStreamPublisher(logger, conn), nil
		},
		dlqPublisher: publishers.NewJetstreamPublisher(logger, client),
		dlqSubject:   strings.TrimSuffix(dlqSubjectRoot, ".") + ".parse-error",
		errorSource:  errorSource,
	}
}

func (h *cdeventsHandlerManager) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		h.logger.Debug("Received request", "method", r.Method, "path", r.URL.Path, "content_type", r.Header.Get("Content-Type"))

		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		payload, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Unable to read request body", http.StatusBadRequest)
			return
		}

		event, err := h.parse(r, payload)
		if err != nil {
			h.logger.Error("Failed to parse request body into CDEvent", "error", err.Error())
			if publishErr := h.publishParseError(r.Context(), r, payload, err); publishErr != nil {
				h.logger.Error("Failed to publish parse error to DLQ", "error", publishErr.Error())
				http.Error(w, "Unable to publish message to DLQ", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}

		h.logger.Debug("Parsed CDEvent successfully", "event_type", event.GetType(), "event_id", event.GetSubjectId())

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

		h.logger.Debug("Published CDEvent successfully", "subject", event.GetType(), "event_id", event.GetSubjectId())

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
	event.SetSource(h.errorSource)
	event.SetType("dev.cdevents.error")
	event.SetTime(receivedAt)

	var originalPayload interface{} = string(payload)
	if json.Valid(payload) {
		originalPayload = json.RawMessage(payload)
	}
	metadata := map[string]string{
		"error":        parseErr.Error(),
		"method":       r.Method,
		"path":         r.URL.Path,
		"content_type": r.Header.Get("Content-Type"),
		"received_at":  receivedAt.Format(time.RFC3339Nano),
	}
	if giteaEvent := r.Header.Get("X-Gitea-Event"); giteaEvent != "" {
		metadata["gitea_event"] = giteaEvent
	}
	data := struct {
		Metadata map[string]string `json:"metadata"`
		Payload  interface{}       `json:"payload"`
	}{
		Metadata: metadata,
		Payload:  originalPayload,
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
	h.logger.Debug("Published parse error to DLQ successfully", "subject", h.dlqSubject, "event_id", event.ID())
	return nil
}
