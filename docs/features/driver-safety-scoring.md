# Feature: Driver safety scoring (IPC W4)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-13 |
| **Wave** | IPC W4 |
| **Related** | [alert-rules-webpush](alert-rules-webpush.md) · [trip-alert](trip-alert.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P4, D5) · [competitive-implementation-plan](../competitive-implementation-plan.md) (W1-07) |

## Goal / problem statement

Driver Safety UI is a “coming soon” stub. Catalog `drivers.safety` / OpenAPI `safetyScore` can show static seed numbers with no engine behind them — a false differentiator.

Operators need an **honest, entitlement-gated** daily score from real alert events, history for coaching, and a queue to track follow-ups — without ML or invented scores.

## Locked decisions (D5 + open Q4)

| # | Decision |
|---|----------|
| **D5** | Deterministic event rules (overspeed / harsh / idle) → **daily** score 0–100. **No ML.** Entitlement `driver_safety` on **Enterprise** only (already in `PlanEntitlements`). |
| Weights (Q4) | Deduction pool per UTC day from scored alert types only: **overspeed 40%**, **harsh_braking 40%**, **idle_timeout 20%** of the total deduction budget. |
| Formula | Start at **100**. Each scored alert of type *t* subtracts `weight_t × min(count_t, cap_t) / cap_t × 100` points from that day’s score, then clamp `[0, 100]`. Caps: overspeed **5**, harsh **5**, idle **10** events/day. Integer score = `round`. |
| Input events | Consume **`alert.created`** where `type` ∈ `{overspeed, harsh_braking, idle_timeout}` and the alert’s vehicle has an assigned `driver_id` for that day (prefer trip `driver_id` at alert time; else vehicle’s current assigned driver). Other alert types **do not** affect score. |
| Attribution | If no driver can be attributed → skip (no anonymous score row). |
| Rollup | Worker: on each matching `alert.created`, bump that driver’s **UTC date** component counters; recompute that day’s score; upsert `driver_score_daily`; emit `driver.score.updated`. Optional nightly reconcile job may recompute from `alerts` table for the prior UTC day (idempotent). |
| Catalog honesty | **Stop serving fake scores.** `GET /drivers` / create/update must **not** invent a display score from seed `drivers.safety`. Prefer: omit `safetyScore` from list responses **or** set `null` / omit when no `driver_score_daily` row for “today” (UTC). Latest daily score may be mirrored to `drivers.safety` **only** by the scoring worker (never client/catalog mutation as source of truth). |
| Coaching | Auto-create `driver_coaching_items` when a day’s score drops **below 70** (one open item per driver per day max) or Manager creates manually from an alert. Status: `open` → `acknowledged` → `done` (or `dismissed`). |
| Authz | Viewer+ **read** safety + coaching list; Manager+ (Write) **PATCH** coaching. Entitlement `driver_safety` on all safety/coaching routes. |
| Out of W4 | Distance/vehicle normalization, confidence intervals, disputes, weekly aggregates as primary model, ML, school safety alerts. |

### Score example

UTC day with 2 overspeed, 1 harsh, 0 idle:

- overspeed contrib = `0.40 × min(2,5)/5 × 100` = 16  
- harsh contrib = `0.40 × min(1,5)/5 × 100` = 8  
- idle contrib = 0  
- score = `round(100 − 24)` = **76**

## Scope

### In scope

- Feature doc (this file)
- Entitlement wiring: handlers + `EntitlementPathGates` + matrix (constant already on Enterprise)
- Migration `driver_score_daily` + `driver_coaching_items`
- Scoring worker on `alert.created` (+ optional daily reconcile ticker)
- API: safety summary, history, coaching list/patch (+ optional create)
- Events: `driver.score.updated`, `driver.coaching.created`
- Web: replace coming-soon Safety tab with score + history + coaching; hide without entitlement
- Tests + OpenAPI + `docs/api/implemented.md`; mark W4 done in closure plan

### Out of scope

- W7 fuel probes, W9 PWA, W11 OTel
- Distance-normalized / peer-relative scores
- Driver-facing coaching app
- Changing alert rule catalog (W8 stays source of scored event types)

## Dependencies

- Domains: alerts (`alert.created`), trips/vehicles for driver attribution, billing `driver_safety`
- Workers: alerts engine (W8) already producing scored types
- Web: driver record Safety tab, entitlement maps / Billing labels (already have `driver_safety`)

## API

All under `/api/v1`. Auth: org JWT + `X-Org-Id`. Entitlement: `driver_safety`.

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| GET | `/drivers/{driverId}/safety` | Viewer+ | Latest daily score + today’s components + open coaching count |
| GET | `/drivers/{driverId}/safety/history` | Viewer+ | Query `from`/`to` (date) or `days` (default 30); ascending by date |
| GET | `/coaching` | Viewer+ | Query `driverId?`, `status?` (`open`\|`acknowledged`\|`done`\|`dismissed`), paging |
| POST | `/coaching` | Write | Optional manual item (`driverId`, `alertId?`, `notes?`) → `open`; emits `driver.coaching.created` |
| PATCH | `/coaching/{id}` | Write | `status`, `notes`; audit |

### `GET /drivers/{id}/safety` response

```json
{
  "driverId": "drv_…",
  "date": "2026-08-13",
  "score": 76,
  "components": {
    "overspeed": 2,
    "harshBraking": 1,
    "idleTimeout": 0,
    "deduction": 24
  },
  "updatedAt": "2026-08-13T14:02:00Z",
  "openCoachingCount": 1
}
```

When no row for today: `score` **null**, `components` zeroed, `updatedAt` omitted — UI shows “No score yet” (not a fake 0/100 from catalog).

### History item

```json
{ "date": "2026-08-12", "score": 81, "components": { "overspeed": 1, "harshBraking": 0, "idleTimeout": 2, "deduction": 12 } }
```

### Coaching item

```json
{
  "id": "dci_…",
  "driverId": "drv_…",
  "alertId": "alt_…",
  "status": "open",
  "scoreDate": "2026-08-13",
  "notes": "",
  "createdAt": "…",
  "updatedAt": "…"
}
```

### Catalog `Driver.safetyScore`

- OpenAPI: `safetyScore` becomes **nullable** (breaking honesty fix vs required fake number).
- List/detail: prefer latest **today** score from `driver_score_daily`; else `null`. Do not fall back to arbitrary seed integers as “live” scores.

## Database

Migration `000077_driver_safety_scoring.sql`:

```sql
CREATE TABLE IF NOT EXISTS driver_score_daily (
  tenant_id   TEXT NOT NULL REFERENCES tenants(id),
  driver_id   TEXT NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,
  score_date  DATE NOT NULL,
  score       INT NOT NULL CHECK (score >= 0 AND score <= 100),
  components  JSONB NOT NULL DEFAULT '{}'::jsonb,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, driver_id, score_date)
);

CREATE INDEX IF NOT EXISTS driver_score_daily_tenant_date_idx
  ON driver_score_daily (tenant_id, score_date DESC);

CREATE TABLE IF NOT EXISTS driver_coaching_items (
  id          TEXT PRIMARY KEY,
  tenant_id   TEXT NOT NULL REFERENCES tenants(id),
  driver_id   TEXT NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,
  alert_id    TEXT REFERENCES alerts(id) ON DELETE SET NULL,
  score_date  DATE,
  status      TEXT NOT NULL DEFAULT 'open'
                CHECK (status IN ('open', 'acknowledged', 'done', 'dismissed')),
  notes       TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS driver_coaching_tenant_status_idx
  ON driver_coaching_items (tenant_id, status, updated_at DESC);

CREATE INDEX IF NOT EXISTS driver_coaching_driver_idx
  ON driver_coaching_items (tenant_id, driver_id, created_at DESC);

-- At most one auto-open coaching row per driver per score day (manual rows use NULL score_date or distinct alert).
CREATE UNIQUE INDEX IF NOT EXISTS driver_coaching_auto_day_uq
  ON driver_coaching_items (tenant_id, driver_id, score_date)
  WHERE score_date IS NOT NULL AND status IN ('open', 'acknowledged');
```

`components` JSON shape:

```json
{
  "overspeed": 2,
  "harshBraking": 1,
  "idleTimeout": 0,
  "deduction": 24
}
```

## Worker

Package: `internal/driversafety` (+ `postgres` + `worker`).

1. Subscribe to `alert.created`.
2. If `type` not in scored set → return.
3. Resolve `driverId` (trip active for vehicle at `occurredAt`, else assigned driver on vehicle).
4. Upsert counters for `(tenant, driver, UTC date)`; recompute score; UPDATE `drivers.safety` mirror to that score (optional compat).
5. If score &lt; 70 and no open/acked auto item for that `score_date` → insert coaching item; emit `driver.coaching.created`.
6. Emit `driver.score.updated` (`driverId`, `date`, `score`, `components`).

Nightly reconcile (same process, ticker ~01:10 UTC): for prior day, recount scored alerts per attributed driver and upsert (idempotent).

## Event changes

| Type | Producer | Consumers | Payload |
|------|----------|-----------|---------|
| `driver.score.updated` | scoring worker | (webhooks later; audit optional) | `driverId`, `date`, `score`, `components` |
| `driver.coaching.created` | scoring worker / coaching API | notifications (optional later) | `coachingId`, `driverId`, `alertId?`, `scoreDate?` |

Document in `events.md` in the same PR as first producer.

## UI (ostoul-web)

- Driver record **Safety** tab: when `driver_safety` entitled → current score (or “No score yet”), small history spark/table (last 14–30 days), coaching list with status actions for Write roles.
- Without entitlement → hide Safety tab (or keep tab but plan-required empty state — **locked: hide tab** when entitlement missing to avoid coming-soon clutter).
- Stop mapping seed `safetyScore` as meaningful list badge when null; show “—” .
- i18n: en / fr / ar.

## Edge cases

- Alert without attributable driver → no score update.
- Multiple alerts same type same day → count toward cap; over-cap does not deepen deduction further.
- Soft-deleted driver → coaching/score reads 404.
- Professional / Starter → 403 `plan_required` on safety/coaching APIs.
- Replayed `alert.created` (same idempotency) → consumer must not double-count (prefer recount-from-alerts for that day on each event, or store applied `alert_id` set — **locked: recount day’s scored alerts for that driver** on each event for simplicity/correctness).

## Rollout

- Feature flag: entitlement only
- Migration additive
- Rollback: stop worker consumer; routes 404/remove; tables remain

## Acceptance criteria

1. Seeded/simulated overspeed + harsh alerts for an attributed driver move that day’s score below 100 per the locked formula.
2. No static fake `safetyScore` from catalog seed presented as live score when no daily row exists.
3. Starter/Pro → 403 on safety/coaching; Enterprise with entitlement → Viewer read / Manager patch coaching.
4. `driver.score.updated` / `driver.coaching.created` documented and produced.
5. Web: no “coming soon”; history + coaching visible when entitled; tab hidden otherwise.
6. W7 / W9 / W11 untouched.
