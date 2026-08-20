# Feature: Fuel fraud / spend heuristics (COMP-09)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-09 (W2-02) |
| **Related** | [fuel-reconciliation-v2.md](fuel-reconciliation-v2.md) · [fuel-card-import.md](fuel-card-import.md) · [fuel-probes.md](fuel-probes.md) · [fuel-logs.md](fuel-logs.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-02) |

## Goal / problem statement

COMP-02 gave operators a reconciliation ledger and idle-cost attribution. Motive-style **spend controls** still need a fraud / exception loop on top of imported card rows:

- No **telematics-match score** explaining how well a purchase lines up with GPS/probe fills.
- No **card auth heuristics** (time windows, allowed fill geofences, liter caps) — and we are **not** building a native fleet-card product.
- No dedicated **exception queue** with risk priority for review / resolve, linked back to reconciliation.

COMP-09 closes that loop on existing `fuel_card_transactions` + `fuel_fill_events` — **no second fuel engine**.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Import + **heuristic** fraud only. No issuer network / real-time card auth / native fleet card. |
| **D2** | Entitlement stays `fuel_analytics` (same as reconciliation / import). |
| **D3** | Exception queue is a **read model** over imported transactions + fill events; resolve persists on the same row (`fraud_status`), without inventing a parallel ledger. |
| **D4** | Telematics match score is **deterministic** (time / volume / link to fill). No ML. |
| **D5** | “Card auth rules” = tenant **spend policy** (hours, allowed geofences, max liters, odometer jump, volume %). Evaluated on list/read, not at POS. |
| **D6** | Web lives on Fuel analytics (exception strip + resolve), with deep-link into reconciliation status — not a new sidebar product. |

## Scope

### In scope

1. **Telematics-match scoring** for imported transactions vs fill events.
2. **Fraud exception queue** with risk priority and summary counts.
3. **Spend / card-auth heuristics**: time-of-day, allowed geofences, odometer jump, volume variance, max liters.
4. **Resolve** exception (note + actor) without dismissing reconciliation unless the operator does that separately.
5. **Web** exception queue UX on Fuel logs / analytics; en/fr/ar.
6. Simfixture seed (night fill + liter cap policy + resolved demo row).

### Out of scope

- Native fleet card issuance or issuer webhooks
- Receipt OCR
- Real-time card decline at pump
- COMP-05b, COMP-10, COMP-11
- Replacing `fuel_logs`, probe series, or reconciliation endpoints

## Dependencies

- Domains: `internal/fuelanalytics`, geofences, positions / fill events, alerting (idle already in COMP-02)
- Feature docs: [fuel-reconciliation-v2.md](fuel-reconciliation-v2.md), [fuel-card-import.md](fuel-card-import.md), [fuel-probes.md](fuel-probes.md)
- Entitlement: `fuel_analytics`

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/fuel/fraud/exceptions` | Exception queue + telematics match score + flags + risk |
| GET | `/api/v1/fuel/fraud/summary` | Open counts by risk / flag |
| POST | `/api/v1/fuel/fraud/exceptions/{id}/resolve` | Mark exception resolved with optional note |
| GET | `/api/v1/fuel/fraud/policies` | Tenant spend / card-auth heuristic policy |
| PUT | `/api/v1/fuel/fraud/policies` | Upsert policy |

**Auth / tenant:** Viewer+ reads; Write for resolve + policy mutate. Gate: `fuel_analytics`.

## Database changes

- Migration `000101_fuel_fraud_heuristics.sql`:
  - `fuel_card_transactions.fraud_status` (`open` \| `resolved`, default `open`)
  - `fraud_resolve_note`, `fraud_resolved_at`, `fraud_resolved_by`
  - `fuel_spend_policies` one-row-per-tenant heuristic config

## Event changes

- None for MVP (audit via existing `recordAudit` on resolve / policy update)

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Fuel logs / analytics | Exception queue strip: risk filters, score, flags, resolve, open vehicle |
| i18n | en / fr / ar |

## Heuristic model

### Telematics match score (0–100)

Deterministic from transaction + optional linked/nearest fill event:

- Linked match within ±2h raises score; larger time gap lowers it
- Volume agreement vs `estLiters` (when present) raises/lowers score
- `unmatched` / `volume_mismatch` reconciliation statuses pull score down
- Honesty: when no probe fill exists, score stays low with `no_fill_event` rather than inventing GPS

### Exception flags

| Flag | Meaning |
|------|---------|
| `unmatched` | No fill linked |
| `volume_mismatch` | Reconciliation volume flag or heuristic % breach |
| `low_telematics_match` | Score below threshold (default 70) |
| `outside_hours` | `loggedAt` outside allowed hour window (UTC) |
| `outside_geofence` | Fill/position not inside any allowed geofence (when policy lists IDs) |
| `odometer_jump` | Jump vs prior txn exceeds policy km |
| `over_liter_cap` | Liters above `maxLitersPerTxn` when cap &gt; 0 |

### Risk priority

Derived from flags (highest wins): `critical` &gt; `high` &gt; `medium` &gt; `low`.

### Spend policy defaults

- Hours `0`–`24` (always allowed)
- Empty allowed geofence list = no geofence restriction
- `maxOdometerJumpKm` = 2000
- `volumeMismatchPct` = 30 (aligned with COMP-02)
- `maxLitersPerTxn` = 0 (disabled)

## Edge cases

- Dry-run imports never enter the fraud queue (no durable transactions).
- `fraud_status=resolved` rows drop out of the open queue; reconciliation status unchanged.
- Cross-tenant transaction IDs → 404.
- Vehicles without probe data can still flag `unmatched` / time / liter-cap; geofence uses nearest position when no fill lat/lng.
- Empty policy row → defaults (no false critical from missing config).

## Rollout

1. **Slice A** — exception read model + telematics score + resolve + OpenAPI + `api/implemented.md` ✅
2. **Slice B** — spend policy CRUD + geofence/time/odometer/variance heuristics + risk priority ✅
3. **Slice C** — Fuel web exception queue UX ✅
4. **Slice D** — en/fr/ar + competitive plan §9 + seed + this doc ✅

## Acceptance (COMP-09 exit)

- [x] Operators see open fuel exceptions with telematics match score
- [x] Heuristic flags (hours / geofence / odometer / variance) drive risk priority
- [x] Resolve removes from open queue without inventing a second ledger
- [x] Web queue supports review / resolve / link to reconciliation (status + vehicle)
- [x] en / fr / ar chrome shipped
- [x] Entitlement `fuel_analytics` gates routes; Starter → 403

## Open questions

- Q1: Local timezone for hour windows? **Default:** UTC for v1; tenant TZ later.
- Q2: Auto-resolve fraud when reconciliation is dismissed? **Default:** no — operator resolves fraud explicitly.
- Q3: Alert fan-out on new critical exceptions? **Default:** out of scope; queue + summary only.
