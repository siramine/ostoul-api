# ADR-0004: Postgres as system of record

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

The scaffold used in-memory stores. We need durable, multi-tenant data for fleets, vehicles, devices, alerts, and telemetry.

## Decision

PostgreSQL 16 is the system of record for all Ostoul domain data. Access via `pgx` pools. Positions use plain Postgres tables initially (TimescaleDB deferred).

## Consequences

### Positive

- Simple local ops with docker compose
- Strong transactional outbox support
- Familiar SQL migrations (goose)

### Negative / trade-offs

- Position volume may need hypertables later
- Must enforce `tenant_id` on every query

## Alternatives considered

- MongoDB — weaker relational joins for fleet domain
- Timescale from day one — extra ops before we need it
