# Feature: Kafka bus and outbox relay

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-30 (P2 durability) |
| **Related ADRs** | ADR-0002, ADR-0005, ADR-0007 |

## Goal / problem statement

Durable event fan-out from ingestion to workers via Kafka with outbox relay.

## Scope

### In scope

- Kafka compose (KRaft)
- `internal/eventbus/kafka` (+ retry/DLQ consumer loop)
- `cmd/ingest` outbox relay with claim leases
- Postgres + Kafka DLQ, processed_events
- Partition key = vehicleId (fallback deviceId/tenantId)

### Out of scope

- Multi-cluster Kafka
- Schema registry
- Dedicated retry topic (in-process backoff for now)

## Dependencies

- Postgres outbox (`claimed_at` lease)
- Kafka brokers (`ostoul.events`, `ostoul.events.dlq`)

## API changes

- None (internal)

## Database changes

- event_outbox (+ claimed_at), event_dlq (+ kafka coords), processed_events

## Event changes

- Transport for catalog events

## UI changes

- None

## Edge cases

- Broker down during relay (claim lease expires → retry)
- Duplicate deliveries (idempotency + position ON CONFLICT)
- Handler failures (RetryPolicy then dual DLQ, then commit)
- Poison undecodable messages (DLQ + commit)

## Rollout plan

- `OSTOUL_EVENTBUS_DRIVER=kafka`
- Apply migration `000014_kafka_durability_p2.sql`

## Open questions

- When to introduce a delayed retry topic vs in-process backoff at higher scale
