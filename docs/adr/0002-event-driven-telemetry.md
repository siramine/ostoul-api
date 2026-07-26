# ADR-0002: Event-driven telemetry fan-out

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

Positions drive trips, geofences, alerts, analytics, and webhooks. Synchronous chaining in the ingestion path would couple features and hurt reliability.

## Decision

Normalized telemetry is published through an internal `EventBus`. Domain features subscribe independently. Start with an in-memory bus for local/dev; production will use a broker behind the same interface.

## Consequences

### Positive

- Loose coupling between features
- Independent scaling of workers
- Clear event contracts

### Negative / trade-offs

- Eventual consistency
- Requires idempotency and DLQ discipline

## Alternatives considered

- Direct service calls from ingestion — rejected (tight coupling)
- Database triggers only — rejected (hard to evolve)
