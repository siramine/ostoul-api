# Feature: Fuel probes Level 3 (IPC W7)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-13 |
| **Wave** | IPC W7 |
| **Related** | [fuel-logs](fuel-logs.md) · [fuel-card-import](fuel-card-import.md) · [fleet-reliability](fleet-reliability.md) · [alert-rules-webpush](alert-rules-webpush.md) · [vehicle-current-state](vehicle-current-state.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P7, D7) |

## Goal / problem statement

Fuel today is manual logs + CSV import. Device models already expose `cap_fuel_probe`, and alert rules accept `fuel_sudden_drop` as a **CRUD stub** (W8), but nothing normalizes probe level onto VCS, detects drops, or charts tank %.

Operators need honest tank level from Traccar attributes → sudden-drop alerts → a probe series for Fuel analytics — without inventing % for vehicles that never report fuel.

## Locked decisions (D7)

| # | Decision |
|---|----------|
| **D7** | Traccar attribute → normalized `fuel_level_pct` on VCS; drop detection in **alerts worker**; entitlement stays **`fuel_analytics`** (Pro+). |
| Normalize | Same ingest path as W6 diagnostics (`diagnosticValues` / position apply in `internal/vehicles/postgres/state.go`). First matching alias wins. Clamp to `[0, 100]`. Liters-only attrs **out of scope** (no tank-capacity conversion in W7). |
| Aliases | `fuelLevel`, `fuel_level`, `fuel_level_pct`, `fuelPercent`, `fuel_pct`, `fuel` (when value ∈ 0–100), Teltonika-style `io89` / `io90` when value looks like % (≤ 100). Prefer % keys over raw `fuel` when both present. |
| VCS columns | `fuel_level_pct REAL`, `fuel_level_updated_at TIMESTAMPTZ` (nullable). Update only when a mapped attr is present; otherwise leave previous values (COALESCE pattern like battery). |
| Series source | **MVP: bucket from `positions.attributes`** (no dedicated samples table). Extract with the same alias map; return time-bucketed avg/min/max. Add samples table later only if volume forces it. |
| Drop window | Compare current level to the **most recent prior position fuel %** within **15 minutes** (skip samples equal to the new % so the just-ingested fix is not treated as previous). Fire when drop ≥ rule threshold (percentage **points**). Default threshold **15** (already in `DefaultAlertRuleThreshold`). |
| Stationary tip | Alert fires on sudden drop regardless of speed. Payload includes `stationary: true` when `speedKmh ≤ 5` so UI can show a theft tip. |
| Worker | Wire `fuel_sudden_drop` eval on `position.received` (W8 stub → real). Emit `alert.created` (existing) + first producer of **`fuel.probe.drop`**. Dedupe: one alert per rule+vehicle+hour (same pattern as battery_low). |
| Gate | API series: Viewer+ + entitlement `fuel_analytics`. Worker eval: only when new + previous fuel % present (no attr → no alert). `cap_fuel_probe` is catalog honesty for hardware UI; do **not** invent levels without attrs. |
| Out of W7 | W9 PWA, W11 OTel, tank-capacity liters→%, fuel refill detection as a separate rule type, dedicated samples hypertable. |

### Drop example

VCS was 72% at T−8m; new position reports 52%; rule threshold 15 → drop 20 ≥ 15 → create `fuel_sudden_drop` alert + `fuel.probe.drop`.

## Scope

### In scope

- Feature doc (this file)
- Migration: `vehicle_current_state.fuel_level_pct`, `fuel_level_updated_at`
- Ingest: extend position apply / diagnostic map with fuel aliases
- Alerts worker: `fuel_sudden_drop` evaluator (replace W8 stub)
- Event `fuel.probe.drop` documented in `events.md`
- API: `GET /fuel/probe/series?vehicleId=&from=&to=&bucket=` (+ optional live level on reliability/vehicle attach if cheap)
- Web: Fuel analytics “Tank level” panel; theft tip when drop alert present
- Tests + OpenAPI + `docs/api/implemented.md`; entitlement gate for series; mark W7 done in closure plan
- Update W8 feature note that `fuel_sudden_drop` is no longer stub-only

### Out of scope

- W9 / W11
- Changing entitlement packaging (still `fuel_analytics`)
- Replacing manual fuel logs / CSV import
- Per-tank capacity configuration
- Geofence-aware theft rules

## Dependencies

- Domains: `vehicle_current_state`, positions ingest, alerts worker, billing `fuel_analytics`, device model `cap_fuel_probe`
- Prior waves: W6 attr map pattern; W8 rule catalog + stub threshold default 15
- Web: `FuelLogsView` analytics section

## Attribute map

| VCS column | Aliases (first match wins) |
|------------|----------------------------|
| `fuel_level_pct` | `fuelLevel`, `fuel_level`, `fuel_level_pct`, `fuelPercent`, `fuel_pct`, then `fuel` / `io89` / `io90` if value ∈ `[0, 100]` |

Values outside 0–100 after parse → ignore (do not write). Non-numeric → ignore.

## API

All under `/api/v1`. Auth: org JWT + `X-Org-Id`. Entitlement: `fuel_analytics`.

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| GET | `/fuel/probe/series` | Viewer+ | Query `vehicleId` (required), `from`, `to` (RFC3339; default last 24h), optional `bucket` (`5m`\|`15m`\|`1h`, default `15m`) |

### Response

```json
{
  "vehicleId": "veh_…",
  "from": "…",
  "to": "…",
  "bucket": "15m",
  "currentPct": 52.0,
  "currentUpdatedAt": "…",
  "capFuelProbe": true,
  "points": [
    { "t": "2026-08-13T10:00:00Z", "avgPct": 71.2, "minPct": 70.0, "maxPct": 72.5, "samples": 4 }
  ]
}
```

- `currentPct` / `currentUpdatedAt` from VCS (null when never reported).
- `capFuelProbe` from assigned device model (false if unknown / no device).
- Empty `points` when no fuel attrs in range — UI shows “—” / “No probe data”, not invented series.
- Other tenants’ vehicles → 404 / not found (tenant isolation).

Register path in `EntitlementPathGates` (+ W12 probe test for `fuel_analytics`).

## Database

Migration `000078_fuel_probe_level.sql` (next after `000077`):

```sql
ALTER TABLE vehicle_current_state
  ADD COLUMN IF NOT EXISTS fuel_level_pct REAL,
  ADD COLUMN IF NOT EXISTS fuel_level_updated_at TIMESTAMPTZ;
```

No dedicated samples table in W7.

## Events

| Type | Producer | Consumers | Payload |
|------|----------|-----------|---------|
| `fuel.probe.drop` | alerts worker | notifications / webhooks (optional), analytics later | `alertId`, `vehicleId`, `ruleId`, `fromPct`, `toPct`, `dropPct`, `threshold`, `stationary`, `lat?`, `lng?` |

Also continues to emit `alert.created` with `type=fuel_sudden_drop` (existing notification fan-out).

Update [events.md](../events.md) in the same PR as first producer.

## Worker behavior

On `position.received` for each active `fuel_sudden_drop` rule:

1. Resolve new fuel % from event attrs (same aliases). Skip if missing.
2. Load prior fuel % from recent `positions` within 15 minutes (skip samples equal to new % to avoid racing ingest dual-write).
3. If previous missing → skip. If drop ≥ threshold → create alert + publish `fuel.probe.drop` and `alert.created`; hourly dedupe.

## UI changes

- `FuelLogsView` (or analytics panel): **Tank level** — sparkline/series from `/fuel/probe/series` when `fuel_analytics` entitled; vehicle picker or first vehicle with data.
- When `capFuelProbe` false and no `currentPct`: empty copy “No fuel probe on assigned device” (honest).
- When a recent `fuel_sudden_drop` alert exists for the selected vehicle: show theft tip (stationary drop).
- i18n: en / fr / ar.
- Alert rule form already lists `fuel_sudden_drop` — keep; remove “stub / W7” wording if any.

## Edge cases

- Refuel (level **up**) → no drop alert.
- Gradual consumption over >15m → no sudden-drop alert (by design).
- Oscillating sensor noise below threshold → no alert.
- Vehicle without fuel attrs → VCS fuel columns stay null; series empty; other fuel features unchanged.
- Starter plan → 403 `plan_required` on series (same as other fuel analytics).

## Rollout

- Entitlement only (no feature flag).
- Additive nullable columns.
- Rollback: stop writing columns / remove route; columns may remain.

## Acceptance criteria

1. Position with `fuelLevel: 80` writes VCS `fuel_level_pct=80` + `fuel_level_updated_at`.
2. Drop ≥ threshold within 15m creates `fuel_sudden_drop` alert + `fuel.probe.drop`.
3. `GET /fuel/probe/series` returns bucketed points for entitled tenant; other tenant isolated.
4. Starter → 403; Pro+ with entitlement → 200.
5. No attrs → no fabricated % in API or UI (“—” / empty).
6. Vehicles without probe/attrs unchanged for existing fuel logs/import paths.
7. OpenAPI + `implemented.md` + `events.md` updated; W7 marked **done** in closure plan.
