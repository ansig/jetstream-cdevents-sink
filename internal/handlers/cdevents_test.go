package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ansig/jetstream-cdevents-sink/internal/publishers"
	"github.com/ansig/jetstream-cdevents-sink/internal/translator"
	cdevents "github.com/cdevents/sdk-go/pkg/api"
	cdeventsv04 "github.com/cdevents/sdk-go/pkg/api/v04"
	"github.com/stretchr/testify/require"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type stubParser struct {
	event cdevents.CDEvent
	err   error
}

func (p stubParser) Parse([]byte) (cdevents.CDEvent, error) {
	return p.event, p.err
}

func requestParserFor(p stubParser) requestParser {
	return func(_ *http.Request, payload []byte) (cdevents.CDEvent, error) {
		return p.Parse(payload)
	}
}

type stubCDEventPublisher struct {
	published cdevents.CDEvent
	err       error
}

func (p *stubCDEventPublisher) Publish(_ context.Context, event cdevents.CDEvent) error {
	p.published = event
	return p.err
}

type stubDLQPublisher struct {
	subject string
	payload []byte
	err     error
}

func (p *stubDLQPublisher) Publish(_ context.Context, subject string, payload []byte) error {
	p.subject = subject
	p.payload = append([]byte(nil), payload...)
	return p.err
}

func TestCDEventsHandlerPublishesParseErrorToDLQ(t *testing.T) {
	const payload = `{"not":"a CDEvent"}`
	dlqPublisher := &stubDLQPublisher{}
	manager := &cdeventsHandlerManager{
		logger:       testLogger(),
		parse:        requestParserFor(stubParser{err: errors.New("invalid CDEvent")}),
		dlqPublisher: dlqPublisher,
		dlqSubject:   "dlq.parse-error",
		errorSource:  "jetstream-cdevents-sink/cdevents",
	}
	request := httptest.NewRequest(http.MethodPost, "/cdevents", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	manager.Handler().ServeHTTP(response, request)

	require.Equal(t, http.StatusAccepted, response.Code)
	require.Equal(t, "dlq.parse-error", dlqPublisher.subject)
	require.NotEmpty(t, dlqPublisher.payload)

	var envelope struct {
		Type string `json:"type"`
		Data struct {
			Metadata map[string]string `json:"metadata"`
			Payload  map[string]string `json:"payload"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(dlqPublisher.payload, &envelope))
	require.Equal(t, "dev.cdevents.error", envelope.Type)
	require.Equal(t, "invalid CDEvent", envelope.Data.Metadata["error"])
	require.Equal(t, "/cdevents", envelope.Data.Metadata["path"])
	require.Equal(t, "application/json", envelope.Data.Metadata["content_type"])
	require.Equal(t, "a CDEvent", envelope.Data.Payload["not"])
}

func TestCDEventsHandlerRetainsMalformedJSONPayload(t *testing.T) {
	const payload = `{"broken":`
	dlqPublisher := &stubDLQPublisher{}
	manager := &cdeventsHandlerManager{
		logger:       testLogger(),
		parse:        requestParserFor(stubParser{err: errors.New("invalid JSON")}),
		dlqPublisher: dlqPublisher,
		dlqSubject:   "dlq.parse-error",
		errorSource:  "jetstream-cdevents-sink/cdevents",
	}
	response := httptest.NewRecorder()
	manager.Handler().ServeHTTP(
		response,
		httptest.NewRequest(http.MethodPost, "/cdevents", strings.NewReader(payload)),
	)

	require.Equal(t, http.StatusAccepted, response.Code)
	var envelope struct {
		Data struct {
			Payload string `json:"payload"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(dlqPublisher.payload, &envelope))
	require.Equal(t, payload, envelope.Data.Payload)
}

func TestCDEventsHandlerPublishesParsedEvent(t *testing.T) {
	event, err := cdeventsv04.NewBuildQueuedEvent()
	require.NoError(t, err)
	publisher := &stubCDEventPublisher{}
	manager := &cdeventsHandlerManager{
		logger: testLogger(),
		parse:  requestParserFor(stubParser{event: event}),
		publisherFactory: func() (publishers.CDEventPublisher, error) {
			return publisher, nil
		},
	}
	response := httptest.NewRecorder()
	manager.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/cdevents", strings.NewReader("{}")))

	require.Equal(t, http.StatusAccepted, response.Code)
	require.Same(t, event, publisher.published)
}

func TestCDEventsHandlerRejectsNonPost(t *testing.T) {
	manager := &cdeventsHandlerManager{logger: testLogger()}
	response := httptest.NewRecorder()
	manager.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/cdevents", nil))

	require.Equal(t, http.StatusMethodNotAllowed, response.Code)
}

func TestGiteaWebhookHandlerSendsUnsupportedEventsToDLQ(t *testing.T) {
	const payload = `{"raw":"payload"}`
	dlqPublisher := &stubDLQPublisher{}
	manager := &cdeventsHandlerManager{
		logger: testLogger(),
		parse: func(r *http.Request, payload []byte) (cdevents.CDEvent, error) {
			return (&translator.Gitea{EventType: r.Header.Get("X-Gitea-Event")}).Parse(payload)
		},
		dlqPublisher: dlqPublisher,
		dlqSubject:   "dlq.parse-error",
		errorSource:  "jetstream-cdevents-sink/webhook/gitea",
	}
	request := httptest.NewRequest(http.MethodPost, "/webhook/gitea", strings.NewReader(payload))
	request.Header.Set("X-Gitea-Event", "unknown")
	response := httptest.NewRecorder()

	manager.Handler().ServeHTTP(response, request)

	require.Equal(t, http.StatusAccepted, response.Code)
	require.Equal(t, "dlq.parse-error", dlqPublisher.subject)
	var envelope struct {
		Source string `json:"source"`
		Data   struct {
			Metadata map[string]string `json:"metadata"`
			Payload  map[string]string `json:"payload"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(dlqPublisher.payload, &envelope))
	require.Equal(t, "jetstream-cdevents-sink/webhook/gitea", envelope.Source)
	require.Equal(t, "unknown", envelope.Data.Metadata["gitea_event"])
	require.Equal(t, "payload", envelope.Data.Payload["raw"])
}
