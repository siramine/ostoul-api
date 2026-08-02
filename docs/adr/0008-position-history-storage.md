# ADR-0008: Position history storage (Postgres vs Timescale)

| Field | Value |
|-------|-------|
| **Status** | superseded by [ADR-0014](0014-timescale-position-history.md) |
| **Date** | 2026-07-29 |
| **Deciders** | Ostoul platform |

## Context

Positions are written on every ingest tick and queried for live map, trip playback, and analytics. ADR-0004 deferred TimescaleDB. I7 requires an explicit decision before volume forces an emergency migration.

Current shape (at decision time): plain Postgres `positions` with `(tenant_id, vehicle_id, recorded_at DESC)` indexes. Local/dev volume was modest; no retention SLO was enforced yet.

## Decision

**Originally:** stay on plain PostgreSQL through commercial MVP.

**Update (2026-08-02):** pilot target of 500 devices @ 5s (~8.6M rows/day) trips the triggers below. See **ADR-0014** for Timescale hypertable + compression + retention.

Triggers that justified the cutover:

1. Sustained insert rate or table size makes vacuum/index maintenance a clear ops burden
2. History query p95 (vehicle range / trip breadcrumbs) misses product SLOs after index tuning
3. We commit to multi-month retention with automated compression/drop policies

## Consequences

Superseded — retained for history.

## Alternatives considered

- **Timescale now** — chosen in ADR-0014
- **ClickHouse / other OLAP** — splits SoR; worse fit for transactional trip/alert joins
- **Postgres native RANGE partitioning on recorded_at** — viable middle step if Timescale is still unwanted
