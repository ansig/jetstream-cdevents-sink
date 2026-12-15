# Jetstream CDEvent Sink

This project is a [Nats JetStream][1] event sink for [CDEvents][1].

It has HTTP endpoints both for ingesting messages in CDEvents format and for
adapting messages of various formats into CDEvents.

It requires a NATS server with JetStream enabled. The configured CDEvents and
DLQ streams must already exist before the sink starts; startup checks their
names and subject filters. By default, the streams must capture `dev.cdevents.>`
and `dlq.>` respectively. Stream names and subject roots can be changed in the
configuration file.

## Architecture

![Architecture Diagram](docs/architecture.png)

[1]: https://docs.nats.io/nats-concepts/jetstream
[2]: https://cdevents.dev/
