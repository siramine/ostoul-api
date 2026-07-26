# Feature: Traccar Position Ingestion Bridge

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | ADR-0001, ADR-0002 |

## Goal / problem statement

Devices speak many protocols. Ostoul needs reliable positions without owning protocol code. Traccar should decode and forward; Ostoul should normalize, store, and fan out events.

## Scope

### In scope

- Webhook ingress `/internal/traccar/webhook`
- Device ID mapping
- Normalization to `telemetry.Position`
- Publish `position.received`, `device.online`, `device.offline`

### Out of scope

- Traccar UI
- Complex alert rule DSL (overspeed worker is separate)

## Dependencies

- Domains: devices, telemetry, ingestion, eventbus, traccar
- External systems: Traccar, Postgres, Kafka
- Feature docs: [position-domain-workers.md](position-domain-workers.md)

## API changes

- Internal webhook only (not public product API)

## Database changes

- `device_mappings`, `positions` (+ outbox) tables

## Event changes

- Produced: `position.received`, `device.online`, `device.offline`
- Consumed: Kafka workers handle `position.received` (trip / geofence / overspeed)

## UI changes

- Live map will consume Ostoul position APIs (not Traccar)

## Edge cases

- Unknown Traccar device ID
- Duplicate position deliveries (idempotency key)
- Invalid / zero fix

## Rollout plan

- Feature flag: `OSTOUL_TRACCAR_ENABLED`
- Start in staging with webhook secret
- Rollback: disable webhook / flag

## Open questions

- Prefer webhook vs Traccar event forwarding to Kafka?
- Store raw Traccar payloads temporarily for debug?
