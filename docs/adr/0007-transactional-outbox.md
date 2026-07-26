# ADR-0007: Transactional outbox

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

Position ingest must not lose domain events if Kafka is briefly unavailable. Writing to DB and Kafka in separate steps risks inconsistency.

## Decision

Use a transactional outbox: in one Postgres transaction, insert `positions` (and related rows) plus `event_outbox`. `cmd/ingest` polls unpublished rows (`FOR UPDATE SKIP LOCKED`), publishes to Kafka, then sets `published_at`.

## Consequences

### Positive

- At-least-once delivery with recoverability
- API path stays simple and reliable

### Negative / trade-offs

- Polling lag (seconds)
- Need idempotent consumers (`processed_events`)

## Alternatives considered

- Dual write API→Kafka+DB — rejected
- Listen/NOTIFY only — not durable across partitions
