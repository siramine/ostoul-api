# ADR-0008: Position history storage (Postgres vs Timescale)

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-29 |
| **Deciders** | Ostoul platform |

## Context

Positions are written on every ingest tick and queried for live map, trip playback, and analytics. ADR-0004 deferred TimescaleDB. I7 requires an explicit decision before volume forces an emergency migration.

Current shape: plain Postgres `positions` with `(tenant_id, vehicle_id, recorded_at DESC)` indexes. Local/dev volume is modest; no retention SLO is enforced yet.

## Decision

**Stay on plain PostgreSQL** for position history through the commercial MVP. Revisit Timescale (or native partitioning) when any of these hold:

1. Sustained insert rate or table size makes vacuum/index maintenance a clear ops burden
2. History query p95 (vehicle range / trip breadcrumbs) misses product SLOs after index tuning
3. We commit to multi-month retention with automated compression/drop policies

Until then: keep Postgres, document retention as an application concern (manual prune / future job), and avoid a Timescale image swap in compose.

## Consequences

### Positive

- No new ops surface (Timescale image, hypertables, compression policies)
- Matches existing migrations, outbox transactions, and local compose
- Leaves a clear upgrade path without rewriting domain code

### Negative / trade-offs

- Large position tables will eventually need partitioning or Timescale
- Retention is not automatic yet

## Alternatives considered

- **Timescale now** — premature ops cost; no measured trigger yet
- **ClickHouse / other OLAP** — splits SoR; worse fit for transactional trip/alert joins
- **Postgres native RANGE partitioning on recorded_at** — viable middle step if Timescale is still unwanted when triggers fire
