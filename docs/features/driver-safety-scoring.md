# Feature: Driver safety scoring & coaching program (COMP-07)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-20 |
| **Wave** | IPC W4 → Competitive Wave 1 — COMP-07 (W1-07) |
| **Related** | [alert-rules-webpush](alert-rules-webpush.md) · [trip-alert](trip-alert.md) · [competitive-implementation-plan](../competitive-implementation-plan.md) (W1-07) |

## Goal / problem statement

IPC W4 shipped deterministic daily scores and a coaching queue. Operators still lacked a **fleet-wide safety program**: dashboard rollup, coaching SLA clocks, report-ready score explanations, and one-click coaching from alerts.

COMP-07 extends the existing `/drivers/{id}/safety` + `/coaching` model — no second coaching engine.

## Locked decisions (carry forward from W4)

| # | Decision |
|---|----------|
| **D5** | Deterministic event rules → daily score 0–100. **No ML.** Entitlement `driver_safety` on **Enterprise** only. |
| Weights | Overspeed 40%, harsh braking 40%, idle timeout 20%; caps 5 / 5 / 10. |
| Coaching | Auto-open below 70; manual create from alert; statuses `open` → `acknowledged` → `done` / `dismissed`. |
| **COMP-07 SLA** | Computed on read (no new columns): acknowledge within **24h** while `open`; complete within **168h** while `open`/`acknowledged`. States: `ok` \| `due_soon` \| `breached` \| `none`. |
| Authz | Viewer+ read; Manager+ write coaching. |

## Scope

### In scope

1. **Fleet safety rollup** — `GET /safety/summary` (bands, averages, lowest scores, coaching + SLA counts, formula explanation).
2. **Coaching SLA fields** — attached on list/create/patch; optional `?sla=` filter.
3. **Score explanation** — on per-driver safety + fleet summary; reporting hub catalog card.
4. **Alert → coaching one-click** — `POST /coaching` with `alertId` alone resolves driver; web Alert drawer CTA.
5. **Web** — Driver Safety dashboard + coaching queue (People nav); i18n en/fr/ar.
6. **Seed** — `simfixture` daily scores + coaching SLA rows + scored alerts (`make seed`).

### Out of scope

- Video / AI coaching (COMP-15)
- Distance-normalized / peer benchmarks (COMP-18)
- Driver-facing coaching app
- Durable SLA breach events / Kafka notifications

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/safety/summary` | Fleet rollup + coaching SLA counts + formula explanation (Slice A) |
| GET | `/api/v1/drivers/{id}/safety` | Adds `explanation` when a daily score exists |
| GET | `/api/v1/coaching` | Each item includes `sla`; optional `sla=ok\|due_soon\|breached` |
| POST | `/api/v1/coaching` | `alertId` alone allowed (resolves driver from alert vehicle/trip) |

**Auth / tenant:** Viewer+; entitlement `driver_safety`.

## Database changes

None — SLA clocks and explanations are computed from existing `driver_score_daily` / `driver_coaching_items`.

## Event changes

None (reuse `driver.score.updated`, `driver.coaching.created`).

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| People → Driver Safety | Fleet dashboard + coaching queue with SLA filters (Slice B) |
| Alert drawer | One-click **Create coaching** when entitled (Slice C) |
| Driver record Safety tab | Score explanation + SLA hint on coaching rows (Slice C) |
| Reports hub | Catalog card → Driver Safety (Slice C) |
| i18n | en / fr / ar |

## Rollout

1. **Slice A** — fleet summary + SLA fields + OpenAPI + `api/implemented.md` ✅
2. **Slice B** — web dashboard + coaching queue ✅
3. **Slice C** — alert → coaching; score explanation on driver + reports hub ✅
4. **Slice D** — i18n + competitive plan §9 + this feature doc ✅

## Acceptance (COMP-07 exit)

- [x] Fleet safety dashboard shows today's scores, bands, and coaching SLA counts
- [x] Coaching queue shows acknowledge/complete due clocks and breach/due-soon filters
- [x] Driver safety / reports surfaces explain the score formula honestly
- [x] Alert drawer creates coaching in one click (resolves driver from alert)
- [x] en / fr / ar chrome shipped
- [x] Entitlement `driver_safety` gates all routes; Starter/Pro → 403 / plan empty state

---

## IPC W4 baseline (historical)

The original W4 scoring formula, migrations (`000077_driver_safety_scoring.sql`), worker, and per-driver APIs remain authoritative for score math. See git history of this file prior to 2026-08-20 for the full W4 acceptance checklist.
