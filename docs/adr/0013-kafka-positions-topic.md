# ADR-0013: Kafka raw positions topic for async Traccar webhooks

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-02 |
| **Deciders** | Ostoul platform |

## Context

Synchronous Traccar → Ostoul webhook processing holds Traccar’s forward queue for the full positions + outbox TX. Under burst/load this causes retries (`FORWARD_RETRY_ENABLE`) and dropped freshness for the live map.

## Decision

1. Publish validated webhook bodies to Kafka topic **`ostoul.positions.raw`** (key = Traccar device id). Publish is **synchronous with broker ack** (`RequireOne`); HTTP returns `202` only after durable enqueue.
2. Dedicated process **`cmd/ingest-http`** accepts HTTP webhooks and consumes the raw topic into Bridge/Pipeline (dual-write `vehicle_current_state` + outbox).
3. Consume with **N same-group readers** (`OSTOUL_RAW_WEBHOOK_CONSUMER_CONCURRENCY`, default 8) across **24 partitions** so per-device order is preserved while cross-device work is parallel. Readers micro-batch Kafka fetches (`OSTOUL_RAW_APPLY_BATCH_SIZE` / `OSTOUL_RAW_APPLY_BATCH_WAIT`) into one positions+VCS+outbox TX to amortize commit wait.
4. Bounded retries then **durable DLQ** (`ostoul.positions.raw.dlq` + Postgres); **do not commit** the raw offset if DLQ persistence fails.
5. Traccar `FORWARD_URL` points at ingest-http (`:8083`), not the product API.
6. Product API does **not** mount `/internal/traccar/webhook` (Pilot-Trust A2); only `cmd/ingest-http` accepts Traccar webhooks.

Domain events remain on `ostoul.events` via transactional outbox (ADR-0005 / ADR-0007).

## Consequences

### Positive

- Traccar ack latency decoupled from Postgres
- Ingest HTTP scalable independently of product API
- Parallel apply path can sustain ~100 positions/s without losing device ordering

### Negative / trade-offs

- At-least-once raw delivery; Bridge idempotency keys absorb duplicates
- Extra topic/ops surface (raw + raw DLQ)
- Sync Kafka publish still couples accept latency to broker health (mitigated by write timeout + Traccar retry limit sizing)
