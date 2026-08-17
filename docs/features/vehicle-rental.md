# Feature: Vehicle rental

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-11 |
| **Updated** | 2026-08-11 |
| **Related ADRs** | ADR-0003, ADR-0004, ADR-0005 |
| **Parent plan** | [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) |

**Locked defaults (parent plan):** D5 immobilize Enterprise + device capability; D8 charges = CSV / draft lines only (no Stripe invoice items); D10 region limits = geofence set only.

**Closeout (2026-08-11):** R0–R5 shipped; customer attribution join on alerts/trips/positions; trust HTTP tests; worker unit tests for mileage/geofence/region/overdue. Soft-delete / retention for rental PII remains open (O11 align).

## Goal / problem statement

Rental fleets need agreements, availability, checkout/return, mileage & geofence limits, overdue handling, damage, stolen workflow, usage charge drafts, and optional safety-gated immobilization — as a sellable Professional+ vertical, not ad-hoc fleet CRUD.

## Scope

### In scope

- Packages: `internal/rental` (+ shared `internal/immobilize` for stolen / immobilize path)
- HTTP under `/api/v1/rental/…`
- Entitlement `rental` (Professional+)
- Customers, rate plans, agreements, vehicle blocks / availability
- Checkout / return forms with photo object keys + signatures
- Damage reports + cost lines
- Telemetry limits: mileage, allowed geofences, overdue workers + alerts
- Usage charge drafts (recompute; CSV / export — no Stripe invoice items — D8)
- Stolen cases linked to optional immobilize requests
- Customer attribution on alerts/trips/positions by agreement time window (join, not rewrite telemetry)
- Admin UI nav group **Rental** in ostoul-web
- Audit on mutating Admin/Dispatcher actions
- Renter history & return-condition photos / reviews — [renter-history.md](renter-history.md)

### Out of scope

- Stripe invoice line items / payment capture for rental charges (D8)
- Reverse-geocode country region limits (D10 — geofence set only)
- Live Traccar immobilize command (covered in [remote-immobilization.md](remote-immobilization.md) R5)
- Video / ADAS, route optimization
- Rewriting position/trip history for attribution

## Waves (implementation order)

| Wave | Scope |
|------|--------|
| **R1** | Customers, rate plans, agreements CRUD, availability calendar |
| **R2** | Checkout / return / damage |
| **R3** | Mileage, geofence, overdue workers + alerts + events |
| **R4** | Usage billing drafts + utilization reports |
| **R5** | Stolen + live immobilize (depends on R0 immobilize + R3) |

Do **not** start R1 domain code until F0 (this doc + entitlements + planned events) is done.

**R2 shipped:** checkout / return / extend / damage APIs; outbox events `rental.agreement_activated`, `rental.checked_out`, `rental.returned`, `rental.damage_reported`. Photo/signature keys are storage object keys (upload via existing storage paths).

**R3 shipped:** mileage / geofence / region / overdue limits; workers `rental-overdue` + `rental-limits`; events `rental.overdue`, `rental.mileage_exceeded`, `rental.geofence_violated`, `rental.region_violated`; alert types `rental_overdue`, `rental_mileage_exceeded`, `rental_geofence_limit`, `rental_region_limit`; GET breaches + overdue board + limit surfaces in ostoul-web.

**R4 shipped:** usage charge drafts (`GET/POST …/charges` + recompute); utilization report (`GET …/reports/utilization`, CSV via `?format=csv`); meters trip distance since checkout; base + excess km + overtime + damage lines (D8 — no Stripe); best-effort recompute on return; ostoul-web Utilization list + charges on agreement FormSpec.

**R5 shipped:** stolen cases (`POST …/stolen`, list/get/resolve); event `rental.stolen_declared` + alert `rental_stolen`; optional immobilize link on declare; live Traccar `engineStop`/`engineResume` via immobilize worker (ack/fail + `immobilize_failed`); ostoul-web Stolen cases list/detail + immobilize confirm modal (live messaging).

## Entitlement choice

**`rental` (Professional+)** — Enterprise inherits Professional entitlements plus `immobilize`.

| Option | Why not / why |
|--------|----------------|
| Reuse `fleet` | Fleet is core tracking; rental is a commercial vertical with its own packaging |
| Enterprise-only | Competitive sellable claim is Professional+ |
| **`rental`** | Matches plan §3.1; immobilize remains a separate Enterprise flag (D5) |

Rental may *request* immobilize only when both `rental` and `immobilize` are on and device capability allows.

## Dependencies

- Domains: vehicles, branches (optional), geofences, trips, billing, storage uploads, audit
- Shared: [remote-immobilization.md](remote-immobilization.md) for stolen / immobilize
- Feature docs: parent [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md)
- External: Traccar commands only via immobilize worker (not rental package)

## API changes

Base: `/api/v1/rental` — entitlement `rental`; Admin/Dispatcher write, Viewer list (unless noted).

### Registry

| Method | Path | Purpose |
|--------|------|---------|
| GET/POST | `/customers` | Renter identity, docs refs, blacklist |
| GET/PATCH | `/customers/{id}` | |
| GET/POST | `/rate-plans` | Daily/hourly/km, overtime, excess-km |
| GET/PATCH | `/rate-plans/{id}` | |
| GET/POST | `/agreements` | Status machine, vehicle, customer, window, deposit, baselines |
| GET/PATCH | `/agreements/{id}` | |
| POST | `/agreements/{id}/reserve\|activate\|cancel\|close` | Transitions |
| GET | `/availability?from=&to=&branchId=` | Calendar / conflicts |

### Ops

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/agreements/{id}/checkout` | Forms + photos + signatures → active |
| POST | `/agreements/{id}/return` | Odo/fuel/photos → returned |
| GET/POST | `/agreements/{id}/damage` | Checklist + attachments + cost lines |
| POST | `/agreements/{id}/extend` | Extend window |

### Limits & cases

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/agreements/{id}/breaches` | Mileage / geofence / overdue |
| POST | `/agreements/{id}/stolen` | Stolen case (+ optional immobilize suggest) |
| POST | `/stolen/{id}/resolve` | Close case |

### Billing

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/agreements/{id}/charges` | Draft charge lines |
| POST | `/agreements/{id}/charges/recompute` | Base + excess km + overtime + damage |
| GET | `/reports/utilization` | Utilization report |

Immobilize endpoints live under `/api/v1/immobilize/…` — see [remote-immobilization.md](remote-immobilization.md).

**Agreement status:** `draft → reserved → active → returned → closed` (+ `cancelled`, `stolen`).

## Database changes

| Table | Purpose |
|-------|---------|
| `rental_customers` | Renter identity, docs refs, blacklist |
| `rental_rate_plans` | Pricing |
| `rental_agreements` | Status machine + baselines |
| `rental_vehicle_blocks` | reserved / out / maintenance / blocked |
| `rental_checkouts` / `rental_returns` | Forms + photo keys + signatures |
| `rental_damage_reports` | Checklist JSON + attachments + cost lines |
| `rental_agreement_geofences` | Allowed geofence IDs |
| `rental_limit_breaches` | Mileage / geofence / overdue records |
| `rental_usage_charges` | Draft charge lines |
| `rental_stolen_cases` | Case log + linked immobilize requests |

Migrations land with each wave’s first producer PR. Soft-delete / retention hooks for PII align with O11 `data_governance`.

## Event changes

**Planned** (document in [events.md](../events.md); Go constants land with first producer PR):

| Type | When | Consumers |
|------|------|-----------|
| `rental.agreement_activated` | activate / checkout | notifications |
| `rental.checked_out` | checkout | analytics later |
| `rental.returned` | return | usage recompute |
| `rental.overdue` | overdue worker | alerts, notifications |
| `rental.mileage_exceeded` | limits worker | alerts, charges |
| `rental.geofence_violated` | geofence + rental consumer | alerts, optional immobilize policy |
| `rental.region_violated` | region evaluator (geofence-set) | alerts |
| `rental.stolen_declared` | stolen API | notifications, immobilize suggest |
| `rental.damage_reported` | damage create | notifications |

**R3 producers shipped:** workers `rental-overdue` (poll) + `rental-limits` (Kafka: `trip.ended`, `geofence.exited`, throttled `position.received`). Alert types: `rental_overdue`, `rental_mileage_exceeded`, `rental_geofence_limit`, `rental_region_limit`. **R5:** `rental_stolen`, `immobilize_failed`. Immobilize events: see [remote-immobilization.md](remote-immobilization.md).

## UI changes

ostoul-web nav group **Rental**: Customers, Rate plans, Agreements, Availability, Overdue board, Stolen cases, Utilization.

Screens: agreement detail (timeline + map snippet + breaches + charges), checkout/return wizards, damage FormSpec + uploads, immobilize confirm modal (speed-gate messaging — shared).

Billing label en/fr/ar for `rental`.

**DoD:** Each wave ships matching admin UI in the same delivery as the API (see parent plan §7). R1–R5 admin UI shipped in ostoul-web (Rental nav + agreement actions + Overdue + Stolen cases + Utilization + charges + Immobilize).

## Edge cases

- Calendar conflict on reserve → 409
- Cross-tenant IDs → 404
- Viewer cannot mutate; actions audited
- Moving vehicle immobilize → 409 `unsafe_to_immobilize` (shared module)
- Attribution: join by `[checkout_at, return_at]` on agreement `vehicle_id` — never rewrite telemetry (**shipped** on alerts/trips/positions)
- Plan without `rental` → 403

## Rollout plan

1. F0: this doc approved + entitlement + planned events.
2. R1 → R2 (PARTIAL assessment).
3. R3 → R5 (MOSTLY); R5 needs immobilize live.

Feature flag: entitlement gate only for MVP. Rollback: disable entitlement / stop workers; keep tables.

## Open questions

Resolved via parent plan D1–D10. Optional later: immobilize two-person approval required vs optional per tenant (parent §11).
