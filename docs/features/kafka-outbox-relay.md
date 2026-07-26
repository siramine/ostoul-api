# Feature: Kafka bus and outbox relay

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | ADR-0002, ADR-0005, ADR-0007 |

## Goal / problem statement

Durable event fan-out from ingestion to workers via Kafka with outbox relay.

## Scope

### In scope

- Kafka compose (KRaft)
- `internal/eventbus/kafka`
- `cmd/ingest` outbox relay
- DLQ + processed_events

### Out of scope

- Multi-cluster Kafka
- Schema registry

## Dependencies

- Postgres outbox
- Kafka brokers

## API changes

- None (internal)

## Database changes

- event_outbox, event_dlq, processed_events

## Event changes

- Transport for catalog events

## UI changes

- None

## Edge cases

- Broker down during relay
- Duplicate deliveries

## Rollout plan

- `OSTOUL_EVENTBUS_DRIVER=kafka`

## Open questions

- Partition key = tenantId vs deviceId
