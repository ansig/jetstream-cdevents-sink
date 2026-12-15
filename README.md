# Jetstream CDEvent Sink

This project is a [Nats JetStream][1] event sink for [CDEvents][1].

It has HTTP endpoints both for ingesting messages in CDEvents format and for
adapting messages of various formats into CDEvents.

It requires a NATS server with JetStream enabled. The configured CDEvents and
DLQ streams must already exist before the sink starts; startup checks their
names and subject filters. By default, the streams must capture `dev.cdevents.>`
and `dlq.>` respectively. Stream names and subject roots can be changed in the
configuration file.

For servers that require username/password authentication, set `NATS_USER` and
`NATS_PASSWORD` in the environment. Both variables are optional when connecting
to a server without authentication.

## HTTP endpoints

`POST /cdevents` accepts a JSON CDEvent and publishes it to the configured
CDEvents stream. If parsing fails, the sink publishes a `dev.cdevents.error`
CloudEvent to the DLQ stream's `<subjectRoot>.parse-error` subject. Its data
contains parse/request metadata and the original payload.

`POST /webhook/gitea` accepts Gitea webhook JSON and dispatches supported `push`,
`pull_request`, `create`, and `delete` events using the `X-Gitea-Event` header.
Converted events are published to the configured CDEvents stream; unsupported
or invalid messages are sent to the same DLQ subject.

## Architecture

![Architecture Diagram](docs/architecture.svg)

[1]: https://docs.nats.io/nats-concepts/jetstream
[2]: https://cdevents.dev/
