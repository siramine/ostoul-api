# ADR-0005: Kafka event bus

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

Telemetry must fan out to trips, geofences, alerts, and future analytics with durable delivery and consumer groups.

## Decision

Apache Kafka (KRaft single-node in local compose) is the first production `eventbus.Bus` backend. Topic: `ostoul.events` (JSON `Envelope`). DLQ: `ostoul.events.dlq`. In-memory bus remains for unit tests.

## Consequences

### Positive

- Proven at high volume
- Consumer group isolation per worker
- Clear ops path as fleet grows

### Negative / trade-offs

- Heavier local stack than NATS
- Requires outbox to avoid dual-write loss

## Alternatives considered

- NATS JetStream — simpler but deferred
- Direct Kafka from API — rejected (dual-write)
