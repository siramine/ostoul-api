# OSRM Integration Implementation Plan

**Status:** R3 complete — ready for R4/R5  
**Created:** 2026-08-14  
**Updated:** 2026-08-14  
**Engine decision:** keep **OSRM** (no Valhalla / Google for this track)  
**Feature doc:** [features/osrm-routing.md](features/osrm-routing.md)  
**Related:** [job-stops-eta.md](features/job-stops-eta.md), [dispatch-jobs.md](features/dispatch-jobs.md), [traccar-position-ingestion.md](features/traccar-position-ingestion.md), [school-transport.md](features/school-transport.md), [field-service.md](features/field-service.md), [OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md) (C3), [competitive-assessment.md](competitive-assessment.md) §10.3

### Recommended build order (single team)

```text
R0  Platform client + always-on OSRM service + health
  → R1  Road ETAs in dispatch ETA worker (haversine fallback)
  → R2  Job / tracking road polylines on map
  → R3  Trip map-matching + better distance_km
  → R4  School parent/live road ETA + corridor geometry
  → R5  Single-job stop optimize (/table) + assign assist
  → R6  Detour / planned-vs-actual + truck profile (optional)
```

Tracks after **R2** can parallelize (trips vs school vs optimize) if capacity allows.

### Readiness (pre-coding)

| Wave | Ready to code? | Score | First safe slice |
|------|----------------|-------|------------------|
| R0 | **Done** | 8/10 | Lift `cmd/simulate/osrm.go` → `internal/routing`; compose without sim-only profile |
| R1 | **Done** | 8/10 | Swap haversine duration in `ETAWorker` only |
| R2 | **Done** | 7/10 | `GET /jobs/{id}/route` + web overlay GeoJSON |
| R3 | **Done** | 6/10 | Ephemeral `GET /trips/{id}/route?matched=1` via `/match` |
| R4 | After R1 | 7/10 | School live distance/ETA via routing client |
| R5 | After R1 | 5/10 | Suggest reorder; no multi-vehicle VRP |
| R6 | After R2+R3 | 4/10 | Corridor alert + truck.lua; defer if not sold |

**Locked defaults for coding** (override only via explicit decision):

| # | Topic | Default |
|---|--------|---------|
| D1 | Engine | **OSRM only** for this plan; Valhalla / commercial traffic out of scope |
| D2 | Extract | Morocco `data/osm/morocco-*.osm.pbf` → MLD graph (existing `make osrm-build`) |
| D3 | Profile | `car.lua` for MVP; truck/bus Lua = R6 optional |
| D4 | Config | `OSTOUL_OSRM_URL` for API + worker; `OSTOUL_SIM_OSRM_URL` falls back to same if unset |
| D5 | Fallback | On OSRM timeout / 5xx / `NoRoute` → keep current haversine (or crow-flies) behavior; never fail the position pipeline |
| D6 | Throttle | Reuse `OSTOUL_ETA_MIN_INTERVAL_SEC` (default 20s); add optional geometry cache TTL (`OSTOUL_OSRM_GEOMETRY_TTL_SEC`, default 120) |
| D7 | Entitlement | Core road ETA + job polyline ship under existing `dispatch` / `trips` / `school_transport` — **no new sold flag** for R0–R4. Optional `POST …/optimize` may later gate on `dispatch_ops` or Pro+ |
| D8 | Traffic honesty | Document ETAs as **free-flow OSM** (no live traffic). UI copy must not claim “traffic-aware” |
| D9 | Client calls | Browser never talks to OSRM; all routing via ostoul-api |
| D10 | Events | Prefer enriching existing `job.late` / ETA fields; new types only if needed (`route.deviated` in R6) |
| D11 | C3 boundary | R5 = **single-job** reorder via `/table`. Multi-vehicle VRP / capacity / shifts = separate XL epic (assessment C3 “solver”) |
| D12 | Isochrones | Out of scope (needs Valhalla/ORS or grid hack). Revisit only if coverage UX is sold |

---

## 1. Goal

Turn the Morocco OSRM stack already used by `cmd/simulate` into Ostoul’s **production road distance / duration / geometry** backbone so dispatchers, drivers, parents, and public tracking see road-realistic ETAs and paths — without paying a commercial routing provider.

| Audience | Sellable / demo claim after R1–R2 |
|----------|-----------------------------------|
| Dispatchers | “ETA and job path follow Moroccan roads” |
| Customers (tracking links) | More trustworthy arrival windows |
| School parents | Road distance/ETA to child’s stop |
| Ops / pilots | Sim and live share the same graph |

---

## 2. Current state

| Area | Today | Gap |
|------|-------|-----|
| Compose | `osrm` under `--profile osrm` only | Not part of default/staging stack |
| Simulate | `OSTOUL_SIM_OSRM_URL` → `/route` road-follow | Dev-only |
| Client code | `cmd/simulate/osrm.go` | Not shared with API/worker |
| Job ETA | `ETAWorker`: OSRM duration + haversine fallback | Road ETA when `OSTOUL_OSRM_URL` set (R1 done) |
| Job map | `FleetMapJobOverlay` + `GET /jobs/{id}/route` road polyline | R2 done (straight-line fallback when OSRM off) |
| Trips | Raw breadcrumbs + optional OSRM matched geometry (`?matched=1`) | Persist matched km (R3b); better `distance_km` on finalize |
| School live | Haversine to stop | Same crow-flies issue |
| Assign / optimize | Manual stop order | No matrix |
| Docs | job-stops-eta **out of scope**: OSRM | This plan closes that |

---

## 3. Architecture overview

```mermaid
flowchart LR
  subgraph Clients
    WEB[ostoul-web]
    SIM[cmd/simulate]
  end

  subgraph API["ostoul-api"]
    RT[internal/routing]
    DISP[dispatch]
    TRIP[trips]
    SCH[school]
    HTTP[HTTP v1]
  end

  subgraph Workers
    ETA[ETAWorker]
    TW[trip worker]
  end

  OSRM[osrm-routed Morocco MLD]

  WEB --> HTTP
  HTTP --> RT
  ETA --> RT
  TW --> RT
  SIM --> OSRM
  RT --> OSRM
  DISP --> ETA
```

**Package sketch:** `internal/routing`

```go
type Client interface {
  Route(ctx context.Context, profile string, pts []LatLng, opts RouteOpts) (*RouteResult, error)
  Table(ctx context.Context, profile string, pts []LatLng) (*TableResult, error)
  Match(ctx context.Context, profile string, pts []LatLng, opts MatchOpts) (*MatchResult, error)
  Nearest(ctx context.Context, profile string, pt LatLng) (*NearestResult, error)
  Healthy(ctx context.Context) bool
}

type RouteResult struct {
  DistanceM float64
  DurationS float64
  Geometry  []LatLng // decoded GeoJSON / polyline
  Legs      []Leg
}
```

- HTTP timeouts: default **800ms–2s** for ETA path; longer for optimize/match.
- Circuit breaker / “disabled” when `OSTOUL_OSRM_URL` empty → all methods return `ErrRoutingDisabled` and callers fall back.
- Metrics: `routing_osrm_requests_total{api,code}`, `routing_osrm_latency_seconds`, `routing_fallback_total{reason}`.

---

## 4. Features that benefit

### 4.1 Direct consumers (implement in this plan)

| Feature / surface | Wave | OSRM API | Benefit |
|-------------------|------|----------|---------|
| **Job stop ETAs** (`ETAWorker`, `job_stops.eta_at`) | R1 | `/route` | Road duration → late risk + customer trust |
| **Public tracking / field-service portal** | R1–R2 | `/route` + geometry | Honest ETA range + path on map |
| **Job detail / fleet map overlay** | R2 | `/route` `overview=full` | Road polyline instead of straight lines |
| **Driver My Jobs** (ETA to next stop) | R1 | `/route` | Same ETA source as dispatcher |
| **Trip playback / `GET /trips/{id}/route`** | R3 | `/match` | Snapped line; better reported km |
| **Trip `distance_km` accumulation** | R3 | `/match` or matched legs | Less GPS-noise inflation |
| **School parent live** (`/school/parent/.../live`) | R4 | `/route` | Road ETA/distance to child’s stop |
| **School `arrival_imminent`** | R4 | `/route` duration/distance | Fewer false early/late pushes |
| **School route geometry** | R4 | `/route` via ordered stops | Map corridor without hand-drawn polyline |
| **Single-job stop optimize** | R5 | `/table` | Suggest better stop order (C3 lite) |
| **Assign assist** (`/ops/can-assign` enrichment) | R5 | `/table` or `/route` | Rank vehicles by road time to first stop |
| **Simulate road-follow** | R0 | `/route` (existing) | Share client; same URL as prod |

### 4.2 Indirect / downstream beneficiaries

| Feature | How OSRM helps |
|---------|----------------|
| **`job.late` / exception board** | Earlier, more accurate late signals |
| **Dispatch gates / capacity checks** | Optional “ETA vs window” warn on assign (R5+) |
| **Cold-chain shipment jobs** | Same job ETA/path; no cold-chain-specific routing |
| **Waste planned routes** (O13 WM) | Future: build/verify collection path geometry via `/route` |
| **Branches / depots** | Return-to-depot ETA; coverage demos (still no isochrone) |
| **Analytics / executive reports** | Planned vs actual km/min (R6) |
| **Driver safety / harsh events** | Matched roads improve context (optional later) |
| **Fuel / cost narratives** | Road km closer to odometer than haversine |

### 4.3 Explicitly out of this plan

| Item | Why |
|------|-----|
| Live traffic ETAs | OSRM free-flow only (D8) |
| Isochrones / coverage polygons | No native OSRM isochrone (D12) |
| Multi-vehicle VRP / full C3 solver | XL; needs OR-Tools or vendor (D11) |
| Valhalla / Google / Mapbox Directions | Deferred; keep one engine |
| Client-side OSRM | Security + CORS + extract exposure (D9) |
| Replacing geofence auto-arrive | Keep geofence / 150 m proximity; routing does not decide arrive |

---

## 5. Waves (detailed)

### R0 — Platform: client, service, ops

**Goal:** OSRM is a first-class dependency with a shared Go client.

**Work**

- [x] Add `internal/routing` (+ `osrm` implementation) extracted from `cmd/simulate/osrm.go`
- [x] Unit tests with httptest fixture (Ok / NoRoute / 503 / timeout)
- [x] Env: `OSTOUL_OSRM_URL`, `OSTOUL_OSRM_TIMEOUT`, `OSTOUL_OSRM_PROFILE` (default `driving`)
- [x] Wire client in `cmd/api` and `cmd/worker` bootstrap (nil-safe)
- [x] Compose: document running `osrm` for staging; keep `--profile osrm`; add `make compose-osrm` alias + deploy notes
- [x] `GET /ready`: soft OSRM ping (`routing.configured` / `routing.healthy` — API stays up if OSRM down)
- [x] Point simulate at shared client (thin wrapper; `OSTOUL_SIM_OSRM_URL` falls back to `OSTOUL_OSRM_URL`)
- [x] Update [deploy.md](deploy.md) + `.env.example` + [traccar-position-ingestion.md](features/traccar-position-ingestion.md) sim section

**Exit**

- [x] Worker/API can call `Route` in tests against mock
- [x] `make osrm-up` + health documented
- [x] Simulate still works with `OSTOUL_SIM_OSRM_URL` / `OSTOUL_OSRM_URL`

---

### R1 — Road ETAs (highest product leverage)

**Goal:** `job_stops.eta_at` uses OSRM duration when available.

**Work**

- [x] `ETAWorker`: for next pending/en_route stop with coords, `Route(vehicle → stop)`; `eta = now + DurationS`
- [x] Keep speed-based haversine fallback when routing disabled/errors
- [x] Optional: store `eta_source` (`osrm` \| `haversine`) on stop or only in metrics (prefer metrics first to avoid migration)
- [x] Preserve throttle + auto-arrive suggest/auto logic unchanged
- [x] Update [job-stops-eta.md](features/job-stops-eta.md): move OSRM from out-of-scope to in-scope for ETA duration
- [x] Honesty: tracking portal / job UI tooltip or docs — free-flow estimate

**Exit**

- [x] With OSRM up, ETA for Casa urban legs differs measurably from haversine baseline in a fixture test
- [x] With OSRM down, ETA still updates (fallback); no worker crash / DLQ storm
- [x] `job.late` still fires on `window_end`

---

### R2 — Job road geometry

**Goal:** Selected job shows the planned road path.

**Work**

- [x] `GET /api/v1/jobs/{id}/route` (auth + `dispatch`): returns `{ distanceM, durationS, geometry: [[lng,lat],…], legs: […] }` for vehicle/current → remaining stops (or first stop → rest if no live position)
- [x] Cache geometry in memory/Redis keyed by `tenant|job|stopFingerprint|precision` with TTL (D6)
- [x] Web: extend `FleetMapJobOverlay` with optional `geometry` LineString; Job detail + Map view consume `GET …/route`
- [ ] Public tracking page: optional simplified geometry (same precision rules as location snap if any) — deferred (auth map + job detail shipped first)
- [x] Invalidate cache on stop reorder / assign / complete

**Exit**

- [x] Job selected on map → road polyline when OSRM available (straight segments otherwise)
- [x] Endpoint 200 with empty `geometry` when no coords / OSRM down (prefer omit polyline, keep stop markers)

---

### R3 — Trip map-matching

**Goal:** Trip routes snap to roads; distance quality improves.

**Work**

- [x] On trip finalize **or** lazy on `GET /trips/{id}/route?matched=1`: `Match` breadcrumbs (chunk if > OSRM limit)
- [x] Persist optional `trips.matched_geometry` / `matched_distance_km` **or** compute ephemeral first (prefer ephemeral in R3a; persist in R3b if CPU heavy) — **R3a ephemeral shipped** (`matchedGeometry` / `matchedDistanceM` on response; no migration)
- [x] Trip worker: do **not** block ingest on Match; batch/async — match only on GET `?matched=1` (ingest untouched)
- [x] Web trip playback prefers matched geometry when present

**Exit**

- [x] Demo trip corridor follows roads on playback
- [x] Match failure → existing raw route unchanged

---

### R4 — School transport

**Goal:** Parent/ops school distances use the same routing client.

**Work**

- [ ] Parent live + arrival imminent: duration/distance from OSRM when enabled
- [ ] Optional: materialize school route polyline from ordered stops via `/route` (store on `school_routes` or return from GET)
- [ ] Haversine fallback unchanged when OSRM down
- [ ] Update school feature docs

**Exit**

- [ ] Parent live ETA changes with OSRM up vs haversine in integration test
- [ ] Entitlement `school_transport` unchanged

---

### R5 — Optimize + assign assist (C3 lite)

**Goal:** Improve stop order and vehicle pick without a full VRP product.

**Work**

- [ ] `POST /api/v1/jobs/{id}/optimize` → `{ suggestedStopIds: [], savings: { durationS, distanceM } }` using `/table` + greedy or small TSP (≤12 stops hard cap)
- [ ] `POST …/optimize/apply` or patch reorder with idempotency (optional same request `apply=true`)
- [ ] Assign assist: extend can-assign or new hint endpoint with `roadEtaSec` per candidate vehicle
- [ ] Gate: `dispatch` minimum; consider `dispatch_ops` for optimize apply (D7)
- [ ] Web: “Suggest order” on job detail; show savings; user confirms

**Exit**

- [ ] Fixture job with crossed stops → suggestion reduces OSRM duration
- [ ] >12 stops → 400 with clear error
- [ ] Assessment C3 remains “partial” until multi-vehicle solver exists

---

### R6 — Polish / optional differentiation

**Goal:** Planned-vs-actual and heavy-vehicle realism when sold.

**Work (pick as needed)**

- [ ] Detour: compare live match to planned job geometry; alert `route.deviated` if off corridor > N m for T min
- [ ] Planned vs actual report fields on job/trip complete
- [ ] Custom `truck.lua` / bus profile build target in Makefile; `OSTOUL_OSRM_PROFILE`
- [ ] OSM extract refresh runbook (monthly Geofabrik Morocco → rebuild → swap volume)
- [ ] Return-to-depot ETA widget for branches

**Exit**

- [ ] Documented runbook for extract refresh
- [ ] Detour alert only if explicitly enabled per tenant

---

## 6. API changes (sketch)

| Method | Path | Wave | Notes |
|--------|------|------|-------|
| GET | `/api/v1/jobs/{id}/route` | R2 | Planned geometry + aggregates |
| POST | `/api/v1/jobs/{id}/optimize` | R5 | Suggest order; no mutation by default |
| POST | `/api/v1/jobs/{id}/optimize/apply` | R5 | Reorder stops |
| GET | `/api/v1/trips/{id}/route` | R3 | Query `matched=1` → ephemeral OSRM `/match`; always returns raw `points` |
| GET | `/api/v1/routing/health` | R0 | Admin/ops optional; or fold into `/ready` |
| — | School live payloads | R4 | Enrich `distanceM` / `etaAt` source (no new route required) |

Auth: existing job/trip/school gates. No public OSRM proxy.

---

## 7. Database changes

| Wave | Change | Notes |
|------|--------|-------|
| R0–R1 | None required | Metrics-only source tracking preferred |
| R2 | Optional `job_route_cache` table | Only if Redis/memory insufficient; else skip |
| R3b | `trips.matched_distance_km`, `matched_geometry` (JSONB) | Nullable |
| R4 | Optional `school_routes.geometry` | JSONB LineString |
| R5 | None | Reorder uses existing stop APIs |
| R6 | Alert rule type / event | If detour shipped |

Migrations only when persistence is proven necessary (start cache-aside in process).

---

## 8. Event changes

| Event | Wave | When |
|-------|------|------|
| (none) | R0–R5 | ETA field updates stay silent; existing `job.late` / school pushes unchanged |
| `route.deviated` | R6 optional | Live off planned corridor |
| `job.route_optimized` | R5 optional | After apply — skip if timeline already has reorder audit |

Update [events.md](events.md) only when a new type is actually emitted.

---

## 9. UI changes (ostoul-web)

| Screen | Wave | Change |
|--------|------|--------|
| Job detail + Map | R2 | Road polyline overlay; ETA already shown |
| Public track | R2 | Path + free-flow disclaimer if space |
| Trip detail / playback | R3 | Prefer matched line |
| School parent / ops map | R4 | Corridor + ETA |
| Job detail | R5 | “Suggest better order” + apply |
| Assign UI | R5 | Optional road ETA column |
| Settings / status | R0 | Ops-only: routing configured? (optional) |

---

## 10. Ops / deploy

```bash
# Build graph once (slow)
make osrm-build   # data/osm/morocco-*.osm.pbf

# Run router (host :50000 → container :5000)
make osrm-up

# API / worker
OSTOUL_OSRM_URL=http://localhost:50000

# Simulate (compat)
OSTOUL_SIM_OSRM_URL=http://localhost:50000   # or rely on OSTOUL_OSRM_URL
```

Compose service already exists (`deploy/docker/docker-compose.yml` → `osrm`). Staging checklist:

- [ ] Volume with built `.osrm*` artifacts
- [ ] Memory headroom for MLD (size for Morocco; watch on small VMs)
- [x] Restart policy; deploy does not block API on OSRM cold start
- [ ] Backup/rebuild notes when Geofabrik extract updates

---

## 11. Testing strategy

| Layer | Cases |
|-------|-------|
| Unit | Client parse Ok/NoRoute; ETA worker fallback; optimize TSP ≤N |
| Integration | Testcontainers or recorded HTTP; job route 200; ETA differs from haversine |
| Manual | Casa↔Rabat demo job; kill OSRM → UI still works |
| Load | ETA throttle respects interval under 100 pos/s; OSRM not stampeded (singleflight per vehicle) |

**Singleflight:** coalesce concurrent Route(vehicle→same stop) inside throttle window.

---

## 12. Rollout

1. **Dev:** R0 + local `osrm-up`
2. **Staging:** R1 behind always-on URL; compare ETA vs haversine dashboard/metric
3. **Pilot tenants:** R1+R2; collect “ETA feels wrong” feedback (one-way streets / construction = OSM freshness)
4. **GA:** default `OSTOUL_OSRM_URL` in prod compose; sim optional
5. **Rollback:** unset `OSTOUL_OSRM_URL` → instant haversine/straight-line behavior

Feature flag alternative: `OSTOUL_OSRM_ETA=1` if URL must stay set for sim only — prefer URL empty = off (simpler).

---

## 13. Effort & sequencing summary

| Wave | Effort | Depends | Product impact |
|------|--------|---------|----------------|
| R0 | S–M | — | Unblocks all |
| R1 | M | R0 | Highest — trust in ETA/late |
| R2 | M | R0 | Demo-visible paths |
| R3 | M–L | R0 | Trip quality |
| R4 | M | R1 | School SKU trust |
| R5 | L | R1 | C3 lite / dispatch edge |
| R6 | L | R2+R3 | Differentiation |

**Suggested first ship:** R0 + R1 + R2 in one epic (“Road ETAs & job paths”).

---

## 14. Open questions

1. Persist matched trip geometry in R3b or keep compute-on-read? (**R3a = ephemeral; R3b open**)
2. Gate optimize behind `dispatch_ops` or all `dispatch` plans?
3. Should `/ready` fail when OSRM is down in staging only, or never?
4. Multi-country extracts (MA + ES/PT border) before truck profile?
5. Any tenant outside Morocco before GA? (If yes, extract strategy becomes P0)

---

## 15. Exit criteria (epic)

- [x] OSRM documented as production-capable dependency (not sim-only)
- [x] Shared `internal/routing` used by worker (+ API for geometry)
- [x] Job ETAs road-based with haversine fallback
- [x] Job map shows road polyline when OSRM available
- [x] Feature docs updated (`job-stops-eta`, this plan waves checked off) — R1–R3; R4+ still open
- [x] No browser → OSRM traffic
- [x] Honesty: no “live traffic” claims in UI/copy (feature docs + job map free-flow label)
- [x] Trip playback prefers OSRM matched geometry when `?matched=1` succeeds (raw fallback)
