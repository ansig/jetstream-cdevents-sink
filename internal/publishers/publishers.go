package publishers

import (
	"context"
	"log/slog"

	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	cdevents "github.com/cdevents/sdk-go/pkg/api"
	cejsm "github.com/cloudevents/sdk-go/protocol/nats_jetstream/v3"
	cloudeventsv2 "github.com/cloudevents/sdk-go/v2"
	"github.com/nats-io/nats.go"
)

type JetstreamPublisher interface {
	Publish(ctx context.Context, subject string, data []byte) error
}

type jetStreamPublisher struct {
	logger *slog.Logger
	client *natsx.Client
}

func NewJetstreamPublisher(logger *slog.Logger, client *natsx.Client) *jetStreamPublisher {
	return &jetStreamPublisher{
		logger: logger,
		client: client,
	}
}

func (jp *jetStreamPublisher) Publish(ctx context.Context, subject string, data []byte) error {
	js, err := jp.client.JetStream()
	if err != nil {
		return err
	}
	_, err = js.Publish(ctx, subject, data)
	return err
}

type CDEventPublisher interface {
	Publish(ctx context.Context, event cdevents.CDEvent) error
}

type cdEventJetStreamPublisher struct {
	nc     *nats.Conn
	logger *slog.Logger
}

func NewCDEventJetStreamPublisher(logger *slog.Logger, nc *nats.Conn) *cdEventJetStreamPublisher {
	return &cdEventJetStreamPublisher{
		logger: logger,
		nc:     nc,
	}
}

func (cejsp *cdEventJetStreamPublisher) Publish(ctx context.Context, event cdevents.CDEvent) error {
	cloudEvent, err := cdevents.AsCloudEvent(event)
	if err != nil {
		return err
	}

	connOpt := cejsm.WithConnection(cejsp.nc)
	sendopt := cejsm.WithSendSubject(cloudEvent.Context.GetType())

	proto, err := cejsm.New(ctx, connOpt, sendopt)
	if err != nil {
		return err
	}

	client, err := cloudeventsv2.NewClient(proto)
	if err != nil {
		return err
	}

	if err := client.Send(ctx, *cloudEvent); err != nil {
		return err
	}

	return nil
}
