# Feature: Job editor + multi-stop UX (COMP-10b)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-20 |
| **Updated** | 2026-08-20 |
| **Wave** | Competitive Wave 2 — COMP-10b (follow-on to W2-03 / COMP-10) |
| **Related** | [dispatch-jobs.md](dispatch-jobs.md) · [job-stops-eta.md](job-stops-eta.md) · [dispatch-intel-v2.md](dispatch-intel-v2.md) · [dispatch-ops.md](dispatch-ops.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) |

## Goal / problem statement

COMP-10 shipped dispatch intel (ETA honesty, restrictions, depots, profitability) on the existing job route model — but operators still **create/edit jobs in a modal** locked to **pickup + delivery only**. That undercuts multi-stop optimize, route intel, and real dispatch work.

COMP-10b unlocks that value in **ostoul-web**:

1. Full-page **create / edit** (not FormModal).
2. **N ordered stops** (pickup / delivery / waypoint), not a forced P+D pair.

API already supports multi-stop; this is primarily a web UX + routing change.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Full-page editor views: `/jobs/new` (create) and `/jobs/:id/edit` (edit). No FormModal for primary create/edit. |
| **D2** | Stops are an ordered list with `kind` ∈ `pickup` \| `delivery` \| `waypoint`, address, lat/lng. Minimum **1** stop with coordinates to save; recommend ≥2 for a useful route. |
| **D3** | Edit rules: only **pending** (and missing) stops are freely editable/removable. Completed / arrived / skipped / failed stops are read-only on the editor. Reorder applies to pending stops via existing `PUT /jobs/{id}/stops/order` (or recreate order on create). |
| **D4** | Templates + CSV stay **P+D** for this item (explicit defer). **Superseded for templates by COMP-10c** — [job-template-editor.md](job-template-editor.md). CSV still P+D. |
| **D5** | Entitlement `dispatch`; write roles only. Drivers never land on the editor. |
| **D6** | Reuse existing APIs: `POST /jobs` (with stops + optional `vehicleId`/`driverId`), `PATCH /jobs/{id}`, `POST …/assign` when both set on edit, `POST/PATCH/DELETE …/stops`, `PUT …/stops/order`. No new backend package. |
| **D7** | Scope: **ostoul-web + docs** (api docs cross-links only). Manager already sketches multi-stop; no Manager rewrite in this item. |

## Scope

### In scope

1. App routing + `AppView` for job editor (create/edit).
2. `JobEditorView`: customer/priority/notes + **optional vehicle/driver** + stop list + map place + save/cancel.
3. Replace Jobs list “New job” and Job detail “Edit” modal entry points.
4. Multi-stop add / edit address / change kind / remove / reorder (pending).
5. en/fr/ar; update dispatch-jobs + this doc; optional seed with 3+ stops.
6. Competitive plan §9 COMP-10b.

### Out of scope

- Job template multi-stop UI / CSV multi-stop columns (D4)
- Multi-vehicle VRP
- Changing COMP-10 intel semantics
- ostoul-manager / driver / guardian apps
- COMP-11 / COMP-12
- Clearing an existing assignment from the editor (use job detail Assign / status flows)

## Dependencies

- Domains: dispatch jobs + stops (existing)
- Feature docs: [dispatch-jobs.md](dispatch-jobs.md), [job-stops-eta.md](job-stops-eta.md), [dispatch-intel-v2.md](dispatch-intel-v2.md)
- Entitlement: `dispatch`

## API changes

None required for MVP. Documented consumption:

| Method | Path | Use |
|--------|------|-----|
| POST | `/jobs` | Create with `stops[]` + optional `vehicleId`/`driverId` |
| GET | `/ops/can-assign` | Preview gates before create/edit assign |
| POST | `/jobs/{id}/assign` | Assign when both vehicle + driver set on edit |
| PATCH | `/jobs/{id}` | Header fields |
| POST | `/jobs/{id}/stops` | Add stop |
| PATCH | `/jobs/{id}/stops/{stopId}` | Update pending stop |
| DELETE | `/jobs/{id}/stops/{stopId}` | Remove pending stop |
| PUT | `/jobs/{id}/stops/order` | Reorder |

## Database / events

- None

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| `/jobs/new` | Full-page create editor (optional vehicle/driver) |
| `/jobs/:id/edit` | Full-page edit editor (optional assign when both set) |
| Jobs list | “New job” → navigate editor (not modal) |
| Job detail | “Edit” → navigate editor |
| i18n | en / fr / ar |

## Edge cases

- Unsaved navigation: confirm discard (browser `beforeunload` + in-app back).
- Edit job with zero coords: allow save of header; warn that route/ETA need pins.
- In-progress job: cannot delete/reorder completed stops; can append pending stops.
- Optimize remains on job **detail** (post-save), not inside editor.
- Cross-tenant / 404 job id on edit → toast + back to jobs list.

## Implementation plan (slices)

### Slice A — Shell + routing + modal off-ramp ✅

1. Add `jobEditor` view + paths `/jobs/new`, `/jobs/:id/edit`.
2. `JobEditorView` shell: header fields, stop list state model (N stops), map canvas, Save/Cancel.
3. Wire create/edit entry points away from FormModal.
4. Persist create via `POST /jobs` with stops[]; edit header + stop mutations.

### Slice B — Multi-stop editor depth ✅ (shipped with Slice A)

1. Add / remove / kind select / address / map-target place for selected stop.
2. Reorder pending stops (up/down buttons).
3. Enforce D3 read-only rules for non-pending stops.
4. Job map legend supports N stops (not only P/D) on the editor map.

### Slice C — i18n + docs + seed ✅

1. en/fr/ar for editor chrome ✅
2. Mark this doc + competitive §9 COMP-10b done; seed optional 3-stop job ✅
3. Cross-link [dispatch-jobs.md](dispatch-jobs.md) ✅

## Acceptance (COMP-10b exit)

- [x] Create and edit jobs on full-page views (no primary modal)
- [x] Operator can save a job with 3+ stops with coordinates
- [x] Non-pending stops are not silently deleted/reordered on edit
- [x] Jobs list + job detail entry points use the editor
- [x] en/fr/ar shipped
- [x] Templates/CSV unchanged (documented defer)
- [x] Optional seed 3-stop job (`seed_jstop_2` waypoint + delivery)

## Rollout

1. Ship behind normal `dispatch` entitlement (no feature flag).
2. Rollback: restore FormModal entry points + keep `mapStops` (leave editor route unused).
3. Monitoring: create/update job error rates in API logs (existing).

## Open questions

- Q1: Require ≥1 pickup and ≥1 delivery? **Default:** no — any kinds allowed; UI hints “typical P→…→D”.
- Q2: Drag-and-drop reorder vs buttons? **Default:** buttons in Slice B.
- Q3: Template multi-stop in same wave? **Default:** defer (D4).
