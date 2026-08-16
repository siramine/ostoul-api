# ADR-0014: TimescaleDB for position history

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-02 |
| **Deciders** | Ostoul platform |
| **Supersedes** | [ADR-0008](0008-position-history-storage.md) |

## Context

Target load is ≥500 devices @ 5s (~100 positions/s ≈ 8.6M rows/day). ADR-0008 kept plain Postgres until insert/vacuum/query triggers fired. Those triggers are now product requirements for reliable live ops + history.

Live UI continues to read `vehicle_current_state` (not hypertables) for latest fixes.

## Decision

1. Run Postgres via **TimescaleDB** (compose image `timescale/timescaledb`).
2. Convert `positions` to a hypertable on `recorded_at` with PK `(id, recorded_at)`.
3. Enable compression after 7 days and retention drop after 90 days (tunable via Timescale policies).
4. Application prune (`cmd/prune-telemetry`) remains a safety net for audit/outbox/processed_events.

**Amendment (2026-08-16, P1-1):** compression policy moved from **7 days** to **3 days** via migration `000095_positions_compress_sooner.sql`. Horizon chosen in the plan’s 2–3d band and beyond Traccar history retain (default 2d) so late fixes / backfill rarely write into compressed chunks. Retention drop remains **90 days**.

## Consequences

### Positive

- Sustained insert + time-range history queries at pilot scale
- Automatic compression/retention without custom partition jobs

### Negative / trade-offs

- Local volume must be recreated when switching from plain Postgres image
- Unique conflicts use `(id, recorded_at)` instead of `id` alone

## Alternatives considered

- **Native RANGE partitioning** — viable without extension; more ops DIY for compression
- **Stay on plain Postgres** — fails ADR-0008 triggers at 8.6M rows/day
