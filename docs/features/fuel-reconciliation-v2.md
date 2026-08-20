# Feature: Fuel reconciliation + idle cost (COMP-02)

| Field | Value |
|-------|-------|
| **Status** | **done** |
| **Owner** | platform |
| **Created** | 2026-08-19 |
| **Updated** | 2026-08-19 |
| **Wave** | Competitive Wave 1 - COMP-02 |
| **Related** | [fuel-logs.md](fuel-logs.md) · [fuel-card-import.md](fuel-card-import.md) · [fuel-probes.md](fuel-probes.md) · [scheduled-executive-reports.md](scheduled-executive-reports.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

Fuel analytics already ship the raw pieces: manual fuel logs, fuel-card CSV import, per-vehicle `L/100km`, `cost/km`, and tank-probe history.

What is still missing is the **control loop** operators expect from Samsara/Motive-class fuel workflows:

- Imported card transactions are converted straight into `fuel_logs`, so there is no durable reconciliation ledger to inspect later.
- GPS/probe data can show likely fills, but there is no transaction matching workflow or exception handling for missed/mis-sized fills.
- Idle events exist, but their fuel burn is not attributed back into per-vehicle fuel cost, so `cost/km` understates avoidable spend.
- Dispatch sees late stops / offline / critical alerts in `/ops/exceptions`, but not fuel anomalies.
- Executive reports show total liters/cost, not where spend leaked through idle or reconciliation issues.

COMP-02 turns existing fuel analytics into a **reconciliation + exception workflow** without replacing the current fuel log or report systems.

## Scope

### In scope

1. Persist imported fuel-card rows as first-class **fuel transactions** with reconciliation status.
2. Detect candidate **fill events** from probe jumps and/or station proximity; link them to transactions.
3. Flag discrepancies: unmatched transaction, volume mismatch beyond threshold, and out-of-route fill.
4. Compute per-vehicle **idle fuel burn / idle cost** from `idle_timeout` evidence plus engine-hours/duration heuristics and fold it into fuel cost views.
5. Surface fuel anomalies in `/ops/exceptions`.
6. Add a monthly fuel-cost section to scheduled executive reports.

### Out of scope

- Real-time card-network integrations or issuer webhooks
- Receipt OCR (still deferred); fraud / spend heuristics → [fuel-fraud-heuristics.md](fuel-fraud-heuristics.md) (COMP-09)
- New mobile workflows
- Replacing existing `fuel_logs` or probe-series endpoints
- Perfect geospatial station cataloging for every supplier on day one

## Dependencies

- Domains: `internal/fuelanalytics`, `internal/dispatch`, reports, positions/probe data, geofences, alerts
- Feature docs: [fuel-logs.md](fuel-logs.md), [fuel-card-import.md](fuel-card-import.md), [fuel-probes.md](fuel-probes.md)
- Existing data: `fuel_logs`, `fuel_imports`, `positions`, `vehicle_current_state`, trips, alerts (`idle_timeout`)

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/fuel/reconciliation/transactions` | List imported fuel-card transactions with reconciliation status and linked fuel-log metadata |
| GET | `/api/v1/fuel/reconciliation/summary` | Queue counts / mismatch totals / idle-burn totals for dashboard surfaces |
| POST | `/api/v1/fuel/reconciliation/transactions/{id}/match` | Operator override: attach a transaction to a detected fill event |
| POST | `/api/v1/fuel/reconciliation/transactions/{id}/dismiss` | Resolve / suppress a false-positive discrepancy with note |

**Auth / tenant:** Viewer+ for reads, Write for operator actions, entitlement `fuel_analytics`.

## Database changes

- `fuel_card_transactions` ledger table (source-of-truth imported rows after apply)
- `fuel_fill_events` derived table for detected fills (probe jump / station proximity)
- Optional match columns on transaction rows (`matched_fill_event_id`, status, discrepancy payload)
- Idle-cost rollup may remain computed for v1; no dedicated hypertable required initially

## Event changes

- None required for Slice A
- Later slices may publish `fuel.transaction.flagged` / `fuel.transaction.matched` if webhook/report consumers need it

## UI changes

- `ostoul-web` Fuel analytics: reconciliation queue tab / panel
- `/ops/exceptions`: fuel anomaly rows mixed with existing dispatch exceptions
- Scheduled executive report: monthly fuel section with total fuel spend, idle fuel estimate, and unresolved anomalies

## Reconciliation model

### Imported transaction

The durable imported-card row after `POST /fuel/imports` apply:

- supplier import reference (`importId`)
- normalized `vehicleId`, `plate`, `loggedAt`
- `liters`, `costMad`, optional `odometer`
- optional `station`, `cardNumber`, `notes`
- linked `fuelLogId`
- reconciliation fields: `status`, `matchedFillEventId`, `discrepancyFlags[]`

### Fill event

A candidate GPS-detected refill for one vehicle:

- source: `probe_jump` or `station_proximity`
- inferred time window / location
- optional estimated liters from probe delta
- optional matched geofence / station label

### Statuses

- `unmatched`
- `matched`
- `volume_mismatch`
- `out_of_route`
- `dismissed`

## Idle-cost attribution

v1 uses existing signals in this order:

1. `idle_timeout` alerts/events to mark idle episodes
2. engine-hours delta when present
3. fallback to elapsed idle duration

Fuel burn estimate comes from tenant/vehicle default rate config (follow-on slice), then rolls into:

- fleet/month total idle liters + idle cost
- per-vehicle `cost/km` overlays
- executive report monthly fuel section

Honesty rule: when burn rate is inferred from fallback duration rather than engine hours, return a `dataQuality` note rather than pretending it is exact.

## Edge cases

- Import dry-run must not create durable transaction rows.
- Unknown plate rows remain import warnings; they do not create transactions.
- Manual `POST /fuel-logs` entries remain valid but are outside card reconciliation unless explicitly linked later.
- Vehicles without probe data can still reconcile by station proximity only in later slices; Slice A leaves them `unmatched`.
- Cross-tenant import / transaction IDs must 404.

## Rollout plan

1. **Slice A** - persist applied fuel-card rows as `fuel_card_transactions`; add `GET /fuel/reconciliation/transactions`; default status `unmatched` for imported rows started in this slice.
2. **Slice B** - detect fill events + auto-match by probe jump / proximity; add reconciliation summary.
3. **Slice C** - discrepancy detection + `/ops/exceptions` fuel anomalies + operator resolve/dismiss actions.
4. **Slice D** - idle fuel/cost attribution into summary/by-vehicle and scheduled executive monthly report section.
5. Update [api/implemented.md](../api/implemented.md) + [openapi.yaml](../openapi.yaml) each slice.

## Acceptance (COMP-02 exit)

- [x] Applied fuel-card imports create durable transactions separate from raw import metadata
- [x] Operators can see which transactions matched a detected fill and which need review
- [x] Volume mismatch / unmatched rows appear in the exception queue (Slice C done; out-of-route pending)
- [x] Idle fuel burn contributes to monthly fuel cost views and report output (Slice D done; duration-based with default 1.5 L/h burn rate)
- [x] Scheduled executive report includes a fuel spend / idle / anomalies section (Slice D done)

## Open questions

- Q1: Should station proximity use generic geofences, supplier-managed sites, or an internal station registry first? **Default:** generic geofences / nearest active geofence in v1.
- Q2: What threshold should define a volume mismatch? **Default:** configurable later; start with fixed tolerance in Slice B.
- Q3: Should manual fuel logs ever enter the exception queue? **Default:** no, only card-import sourced transactions in COMP-02 v1.
