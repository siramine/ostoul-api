# Feature: Dispatch intelligence v2 (COMP-10)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-10 (W2-03) |
| **Related** | [job-stops-eta.md](job-stops-eta.md) · [osrm-routing.md](osrm-routing.md) · [osrm-integration-plan.md](../osrm-integration-plan.md) · [dispatch-jobs.md](dispatch-jobs.md) · [dispatch-ops.md](dispatch-ops.md) · [branches-depots.md](branches-depots.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-03 / §8.6) |

## Goal / problem statement

Dispatchers already get free-flow OSRM ETAs, job polylines, single-job optimize, and return-to-depot chips. Competitors still win on **traffic-aware ETA as an option**, **truck/weight/bridge honesty**, **multi-depot assist**, and **route cost / profitability hints**.

COMP-10 extends the existing jobs / stops / OSRM read model — **no second dispatcher or routing engine**. Free-flow remains the default and is never relabeled as live traffic (§8.6 / OSRM D8).

## Locked decisions (routing provider)

| # | Decision |
|---|----------|
| **D1** | **Provider = OSRM** for production road ETA / geometry / optimize (same as [osrm-integration-plan.md](../osrm-integration-plan.md) D1). No Valhalla; no Google/Mapbox Directions as the default engine. |
| **D2** | **Traffic-aware ETA is not shipped.** API exposes an explicit `etaMode=traffic` option that returns **honest unavailable** (`trafficAwareAvailable: false`) while still serving free-flow geometry/duration when OSRM is up. Never invent traffic or set `freeFlow: false` without a real traffic provider. |
| **D3** | Choosing a commercial traffic provider later is a **new ADR + feature doc revision** (swap/augment behind `etaMode=traffic`). Until then, UI copy stays free-flow. |
| **D4** | Entitlement stays core **`dispatch`**. Multi-depot hints additionally require **`branches`** + depot lat/lng when listing other depots. |
| **D5** | Truck / weight / bridge: evaluate what we can from vehicle `payload_capacity_kg`, job `requiredPayloadKg`, and OSRM profile name; **bridge / hazmat network limits = unavailable** until OSM restriction data is wired (honest stub, not silent pass). |
| **D6** | Multi-depot helpers reuse `routing.EstimateApproach` (OSRM → haversine) against `branches` with coords — not multi-vehicle VRP. |
| **D7** | Profitability hints are **cost-first**: `distanceKm × routeCostPerKm` when tenant sets `routeCostPerKm` on dispatch settings; optional margin only when job `quotedRevenue` is set. Omit invented revenue. |
| **D8** | Web shows ETA source honesty, restriction warnings, depot hints, and profitability only when data exists — never “live traffic” captions on free-flow. |

## Scope

### In scope

1. Extend `GET /jobs/{id}/route` with `etaSource` / `freeFlow` / `options` / restriction + depot + profitability sections.
2. Explicit `etaMode=free_flow|traffic` query (default free-flow); traffic mode = unavailable until a provider is chosen.
3. Truck / weight checks (payload) + honest bridge unavailable; truck profile note when `OSTOUL_OSRM_PROFILE` is truck-like.
4. Multi-depot ETA hints from vehicle / last stop → tenant branches with coordinates.
5. Route cost / optional margin hints via dispatch settings `routeCostPerKm` (+ optional job `quotedRevenue`).
6. ostoul-web job detail dispatch intel strip; en/fr/ar.
7. Simfixture: cost/km setting + heavy job for capacity warning when useful.

### Out of scope

- Commercial traffic provider integration (D2/D3)
- Multi-vehicle VRP / capacity solver (assessment C3 full)
- Hazmat / legal bridge restriction databases
- Replacing free-flow captions with “live traffic”
- COMP-05b, COMP-09 (done), COMP-11, COMP-12
- Browser → OSRM (D9)

## Dependencies

- Domains: `internal/dispatch`, `internal/routing`, `internal/branches`, vehicles payload capacity
- Feature docs: [job-stops-eta.md](job-stops-eta.md), [osrm-routing.md](osrm-routing.md), [branches-depots.md](branches-depots.md)
- External: OSRM via `OSTOUL_OSRM_URL` (optional; intel stubs still return when off)
- Entitlement: `dispatch` (+ `branches` for multi-depot list)

## API changes

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/api/v1/jobs/{id}/route` | Extended read model: geometry + COMP-10 intel (`?etaMode=`) |
| GET/PATCH | `/api/v1/dispatch/settings` | Add optional `routeCostPerKm` for profitability cost basis |

**Auth / tenant:** Viewer+ read route; Write for settings patch. Gate: `dispatch` (existing).

### Route intel shape (summary)

- `source` / `etaSource`: `osrm` \| `haversine` \| omit when empty
- `freeFlow`: always `true` until a real traffic provider is wired
- `options.etaMode`, `options.trafficAwareAvailable`, `options.trafficAwareReason`
- `restrictions[]`: `{ code, severity, status, message }` (`ok` \| `warn` \| `block` \| `unavailable`)
- `depots[]`: branch ETA hints (`freeFlow: true`)
- `profitability`: `{ status, distanceKm?, estimatedCost?, quotedRevenue?, margin?, currency?, basis? }`

## Database changes

- Migration `000102_dispatch_intel_v2.sql`:
  - `dispatch_tenant_settings.route_cost_per_km` DOUBLE PRECISION NOT NULL DEFAULT 0
  - `jobs.quoted_revenue` DOUBLE PRECISION NOT NULL DEFAULT 0

## Event changes

- None

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Job detail | Dispatch intel strip: ETA source honesty, traffic option unavailable, restriction warnings, depot hints, profitability when data exists |
| i18n | en / fr / ar |

## Rollout

1. **Slice A** — lock provider decision in this doc; extend route read model with source/options + restriction/profitability stubs; OpenAPI + `api/implemented.md` ✅
2. **Slice B** — weight/truck checks + bridge unavailable; multi-depot helpers; cost/km settings + profitability when data exists ✅
3. **Slice C** — web job detail UX ✅
4. **Slice D** — en/fr/ar + competitive plan §9 + seed + this doc ✅

## Acceptance (COMP-10 exit)

- [x] Route response always marks free-flow; `etaMode=traffic` never claims live traffic
- [x] Weight mismatch surfaces as warn/block; bridge stays honest unavailable without OSM restriction data
- [x] Multi-depot hints appear when branches have coordinates (OSRM/haversine)
- [x] Profitability shows cost (and margin only with quoted revenue) when settings/data exist
- [x] Web + en/fr/ar shipped
- [x] No second routing engine; OSRM reuse only

## Open questions

- Q1: First traffic provider candidate (TomTom / HERE / Google)? **Default:** undecided — keep unavailable until ADR.
- Q2: Auto-fill `routeCostPerKm` from fuel analytics fleet average? **Default:** no for v1 — operator sets on dispatch settings.
- Q3: Cap depot hints at N nearest? **Default:** 5.
