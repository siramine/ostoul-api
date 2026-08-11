# Ops & Enterprise CRUD Expansion (No Event Engine)

**Status:** Wave 1–4 done (O1–O11); O12 optional (registry stub here)  
**Created:** 2026-08-09  
**Goal:** Ship high commercial-value capabilities from the competitive assessment **without** changing the telemetry → outbox → Kafka → worker path.

**O12 full verticals (rental + school, including events):** see [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md) — that doc supersedes the registry-only O12 brief below when implementing the complete product.

This plan is for features that are **missing or scaffolded**, implementable as Postgres + REST + web forms/screens, and safe to build in parallel with ingest/alert/trip work.

---

## 1. Why this track

| Constraint | Rule |
|------------|------|
| Event / sensor engine | **Do not** add producers/consumers, new `eventbus.Type` values, outbox rows for these epics, or Traccar protocol changes |
| Allowed side effects | Sync DB writes, `audit` rows, entitlement gates, file storage, optional **API-process cron** / SMTP (same pattern as report schedules) |
| Architecture to reuse | Catalog CRUD, `FormSpec`, RBAC, plan entitlements, `platform/storage`, install workflow patterns |

**In scope commercially:** field ops packaging (inventory, warranty, support), enterprise admin (branches/RBAC), maintenance/compliance depth, dispatch *config* polish, driver *profile* docs (not scoring).

**Out of scope for this track:** driver scoring engine, cold-chain, fuel L2/L3 probes, immobilization, route optimization, video/ADAS, new alert types from sensors, offline driver sync / push. Those belong on the event/sensor roadmap.

---

## 2. Related documents

| Doc | Use |
|-----|-----|
| [competitive-assessment.md](competitive-assessment.md) §§9.5–9.6, 9.11–9.12, **11.x**, 18.10 | Source requirements |
| [OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md) | Current MISSING / SCAFFOLDED scores |
| [commercial-expansion-plan.md](commercial-expansion-plan.md) | Prior commercial phase (reliability, tracking links, i18n, install) — **complement**, do not replace |
| [go-live-feature-gaps.md](go-live-feature-gaps.md) | Trust/SaaS gaps (billing, legal) — close in parallel if still open |
| [go-live-plan.md](go-live-plan.md) | Deploy / pilot gates |
| [roadmap.md](roadmap.md) | Living backlog; Deferred items |
| [architecture.md](architecture.md) | Service boundaries; Traccar = ingest only |
| [events.md](events.md) | **Must stay unchanged** for epics in this plan |
| [adr/0002-event-driven-telemetry.md](adr/0002-event-driven-telemetry.md) | Why sensor fan-out is separate |
| [adr/0004-postgres-as-system-of-record.md](adr/0004-postgres-as-system-of-record.md) | Persistence model |
| [adr/0003-multi-tenant-row-model.md](adr/0003-multi-tenant-row-model.md) | Every new table: `tenant_id` |
| [features/fleet-vehicle-crud.md](features/fleet-vehicle-crud.md) | Pattern: CRUD with **Event changes: None** |
| [features/device-installation-workflow.md](features/device-installation-workflow.md) | Install sessions already event-free |
| [features/scheduled-executive-reports.md](features/scheduled-executive-reports.md) | Allowed cron/SMTP pattern (no Kafka) |
| [features/dispatch-jobs.md](features/dispatch-jobs.md) / [dispatch-gates.md](features/dispatch-gates.md) | Existing jobs; this track only adds templates/import/static gates |
| [features/fuel-logs.md](features/fuel-logs.md) | Manual fuel already exists; do **not** expand probe detection here |
| [api/implemented.md](api/implemented.md) | Register new routes when shipped |
| [features/README.md](features/README.md) · [templates/FEATURE.md](templates/FEATURE.md) | One feature doc per epic before/with implementation |
| ostoul-web `src/lib/forms/specs.ts` · `src/data/nav.ts` | FormSpec + nav patterns |

Assessment snapshot (do not re-litigate here):

- Inventory / warranty / support: [assessment §18.4 Hardware](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md) + package table §18.11  
- Maintenance / compliance partial: [assessment §9.6 feature](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md)  
- Multi-tenant admin partial: [assessment §9.12](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md)  
- Verticals MISSING: [assessment §10](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md) — only **CRUD slices** below

---

## 3. Hard non-goals (protect the event engine)

Do **not** pull these into this expansion even if the competitive assessment lists them:

| Capability | Why excluded | Track elsewhere |
|------------|--------------|-----------------|
| Driver safety scoring engine | Needs alert/trip events | commercial-expansion / Phase B scoring |
| Cold-chain / temperature | Sensor pipeline + alerts | Vertical P1 |
| Remote immobilization | Live speed/ignition + command safety | Vertical P1 |
| Route optimization | External solver | Deferred on roadmap |
| Fuel CAN / probe / theft detection | Telemetry events | Fuel L2/L3 |
| Video / ADAS / waste geofence completion | Hardware or position events | Verticals |
| New Kafka event types / workers | Engine impact | [events.md](events.md) |

Optional later: a **rental/school registry** MVP (contracts, students) is CRUD-only; boarding or usage billing from trips is **not** this track.

---

## 4. Recommended commercial order

Package claim (~200 MAD/vehicle style) today fails partly on **warranty**, **technical support**, and **field inventory** — not on map/trips ([assessment §18.11](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md)).

| Wave | Epic ID | Epic | Commercial outcome | Effort* |
|------|---------|------|--------------------|---------|
| **1** | O1 | Hardware & SIM inventory | Sell “tracker + SIM + stock” honestly | L |
| **1** | O2 | Warranty & RMA | Sell warranty / replacement | M–L |
| **1** | O3 | Support tickets & SLA | Replace Help→roadmap with real support | M–L |
| **2** | O4 | Branches + branch-scoped access | Multi-depot enterprises | L |
| **2** | O5 | Custom roles / fine-grained permissions | Least-privilege managers | L |
| **2** | O6 | Maintenance depth (templates, vendors, costs, approvals) | Credible maintenance product | L |
| **3** | O7 | Driver profile docs + expiry reminders | Compliance without scoring | M |
| **3** | O8 | Job templates, recurring, bulk import | Dispatch ops speed | M |
| **3** | O9 | Hardware catalogue metadata depth | Installer / sales SKU clarity | S–M |
| **4** | O10 | Org branding + saved views | Enterprise polish | M |
| **4** | O11 | Soft delete / restore + retention policy UI | Enterprise admin | M |
| **Optional** | O12 | Rental *or* school **registry** slice only | Vertical wedge without sensors | L |

\*XS–XL per [assessment effort scale](OSTOUL_FEATURE_PROGRESS_ASSESSMENT.md). Estimates are backend+frontend combined order-of-magnitude.

**Suggested first milestone:** **Field Ops Package** = O1 + O2 + O3 (inventory, warranty, tickets). Highest package-readiness unlock; zero event-bus work.

---

## 5. Epic briefs

Each epic gets a `docs/features/<kebab>.md` at implementation time (`Event changes: None`). Briefs below are enough to schedule.

### O1 — Hardware & SIM inventory

**Competitive refs:** [§11.2 Inventory](competitive-assessment.md), assessment Hardware/Inventory SCAFFOLDED.

**Exists today:** devices CRUD, assign/unassign, [device-installation-workflow](features/device-installation-workflow.md), [device-models](data-models/device.md).

**Build:** device + SIM SKUs at existing **sites**; serial/IMEI/ICCID uniqueness per tenant; reservation → assignment → install link → return/retire; in-stock dashboards. (Not client inventory / warehouses.)

**APIs (sketch):** `/hardware-stock/items`, `/hardware-stock/sims`, transitions `reserve|assign|return|retire`; location via existing **sites** (not warehouses).

**Event impact:** None. Link to existing `devices.id` / install session when present.

**Entitlement (suggested):** `hardware_stock` (Professional+) — distinct from future client inventory.

---

### O2 — Warranty & RMA

**Competitive refs:** [§11.5](competitive-assessment.md), package “Hardware warranty” = No.

**Exists today:** device registry only.

**Build:** warranty start/end per device; RMA cases; replacement device swap (repoint `vehicle_id` / mapping carefully); cost attribution; audit history.

**Event impact:** None. Do **not** invent “data continuity” via position rewrite — keep historical `device_id` on positions; document swap semantics in feature doc.

---

### O3 — Support tickets & SLA

**Competitive refs:** [§11.4](competitive-assessment.md), assessment Support tickets MISSING; Help currently docs URL ([go-live gaps](go-live-feature-gaps.md)).

**Exists today:** reliability center (read model), diagnostic timeline (DB-only — [diagnostic-timeline.md](features/diagnostic-timeline.md)).

**Build:** ticket CRUD; link customer/vehicle/device; severity; SLA due-at; assignee; status machine; internal notes; optional email on create/resolve via SMTP (same as reports — **not** Kafka notifications worker types).

**Event impact:** None. Optional: deep-link to reliability vehicle page (read-only).

---

### O4 — Branches / depots / subsidiaries

**Competitive refs:** [§9.12](competitive-assessment.md) Organizations / Branches / Depots.

**Exists today:** fleets, vehicle-groups, sites ([fleet-vehicle-crud](features/fleet-vehicle-crud.md), sites catalog).

**Build:** `branches` (or elevate sites); `users.branch_ids` / membership; filter vehicles/drivers/jobs list by branch for non-Admin; Admin override.

**Event impact:** None. Enforcement is query filters + RBAC (ADR-0003), not workers.

---

### O5 — Custom roles / fine-grained permissions

**Competitive refs:** [§9.12](competitive-assessment.md) Custom roles / fine-grained permissions.

**Exists today:** fixed roles in `internal/auth/rbac.go` ([identity-ent](features/identity-ent.md), [jwt-oidc-auth](features/jwt-oidc-auth.md)).

**Build:** permission catalog; custom role rows; assign to org users; enforce on handlers (start with write surfaces). Keep built-in Admin/Dispatcher/Driver/Viewer as defaults.

**Event impact:** None.

---

### O6 — Maintenance & compliance depth

**Competitive refs:** [§9.6](competitive-assessment.md); assessment Maintenance PARTIAL.

**Exists today:** work orders, schedule-service, compliance documents upload, DVIR ([dvir-checklists](features/dvir-checklists.md)), Overview due-soon.

**Build:** recurring service templates; vendors/workshops; parts/labour lines; approval states; invoice attachments; custom doc types + verification status; configurable reminder windows (cron email).

**Event impact:** None. Reminder job = API ticker or `cmd` cron like [scheduled-executive-reports](features/scheduled-executive-reports.md). Do **not** auto-update odometer from positions in this epic (that touches live state — defer or keep manual/odometer fields as today).

---

### O7 — Driver profile documents & expiry reminders

**Competitive refs:** [§9.5](competitive-assessment.md) profile fields / documents — **exclude** scoring events list.

**Exists today:** drivers CRUD + photos; `safetyScore` UI honesty already gated.

**Build:** licence category/expiry, employee ID, employment status, branch; document attachments; training records; incident **manual** registry; nightly expiry emails.

**Event impact:** None. Scoring, coaching-from-alerts, dispute-of-event-scores → separate epic after scoring engine exists.

---

### O8 — Dispatch templates, recurring, bulk import

**Competitive refs:** [§9.11](competitive-assessment.md) Job templates / Recurring / Bulk import.

**Exists today:** jobs/stops/POD/tracking ([dispatch-jobs](features/dispatch-jobs.md), [proof-of-delivery](features/proof-of-delivery.md)); onboarding CSV for vehicles/drivers.

**Build:** job templates; recurring schedule → materialize jobs; CSV job import; failure-reason catalog; static capacity/eligibility fields evaluated **synchronously** on assign (extend [dispatch-gates](features/dispatch-gates.md) without new bus events).

**Event impact:** Creating a job may still emit existing `job.created` via current dispatch service — **do not add new event types**. Prefer template/import paths that call existing `CreateJob` so behavior stays consistent. No changes to ETA worker logic required for O8.

---

### O9 — Hardware catalogue metadata

**Competitive refs:** [§11.1](competitive-assessment.md).

**Exists today:** `/device-models`, `/firmware`, OTA ([ota-real](features/ota-real.md)).

**Build:** capability flags (CAN, probe, camera, temp), certifications, protocol notes, compatibility rules text/JSON — admin UI.

**Event impact:** None.

---

### O10 — Org branding & saved views

**Competitive refs:** [§9.8](competitive-assessment.md) branding / saved configurations; [§15](competitive-assessment.md) UX.

**Exists today:** exports, report schedules, i18n en/fr/ar.

**Build:** logo + report header footer; user-saved filter presets for list screens.

**Event impact:** None.

---

### O11 — Soft delete / restore & retention policy UI

**Competitive refs:** [§9.12](competitive-assessment.md) Soft deletion / Recovery / Data retention; [§8.8](competitive-assessment.md) privacy.

**Exists today:** GDPR export/erase, prune-telemetry CLI, Timescale retention ([architecture](architecture.md)).

**Build:** soft-delete on catalog entities; restore Admin action; per-tenant retention days + legal-hold flag driving prune config.

**Event impact:** None. Prune remains offline job — do not alter position ingest.

---

### O12 — Optional vertical registry (pick one)

**Competitive refs:** [§10.5 School](competitive-assessment.md) / [§10.6 Rental](competitive-assessment.md).

**Build (rental):** contracts, rates, checkout/return forms, damage checklist files.  
**Build (school):** routes, students, guardians, assigned vehicle — **no** boarding events.

**Full dual-vertical plan (including school Driver/Parent mobile APIs + events):** [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md) · [school-mobile-apps.md](features/school-mobile-apps.md).

**Event impact:** None for registry. Explicitly defer trip-based usage billing and boarding geofences **in this ops-CRUD track only**.

---

## 6. Implementation rules

1. **Feature doc first** — copy [templates/FEATURE.md](templates/FEATURE.md); set **Event changes: None** (or “reuse existing job.* only via CreateJob” for O8).
2. **No edits to** `internal/eventbus` constants, trip/geofence/alert/presence workers, or [events.md](events.md) catalog for these epics.
3. **Tenant isolation tests** for every new list/get-by-id (pattern in existing isolation tests).
4. **Audit** every mutating Admin/Dispatcher action (`recordAudit` pattern).
5. **Entitlements** for sellable packs (`hardware_stock`, `support`, `warranty`, etc.) in billing plans — see [adr/0011-stripe-billing.md](adr/0011-stripe-billing.md).
6. **Web:** prefer `FormSpec` + entity views; add nav under Operations / Admin; en/fr/ar strings.
7. **Update** [api/implemented.md](api/implemented.md) + OpenAPI when routes land.
8. **Do not** mount work on `cmd/worker` unless it is a pure Postgres poller with no `eventbus` subscribe (prefer API ticker or small `cmd/` like prune).

---

## 7. Milestone: Field Ops Package (O1–O3)

**Business objective:** Credibly include inventory, warranty, and technical support in the commercial package without touching telematics reliability.

**Included:** O1, O2, O3 (+ thin O9 if catalogue fields unblock inventory SKUs).

**Excluded:** scoring, cold-chain, immobilization, route opt, MFA challenge (separate trust track), event-bus changes.

**Acceptance criteria (testable):**

- Tenant can receive stock (device + SIM), reserve, assign to vehicle, and see stock levels; cross-tenant IDs 404.
- Tenant can open warranty/RMA for a device, record replacement, and list history; actions audited.
- Tenant can open a support ticket linked to vehicle/device, set severity/SLA due, resolve; Viewer cannot mutate.
- `docs/events.md` and worker subscriptions unchanged in the PR diff.
- Package table rows for inventory/warranty/support can move from MISSING → PARTIAL/MOSTLY in the assessment after QA.

**Success metrics:** sales can demo Field Ops without promising sensor verticals; support volume for “where is my spare?” and “is this under warranty?” drops.

---

## 8. Tracking checklist

| ID | Status | Feature doc | Notes |
|----|--------|-------------|-------|
| O1 Inventory | done | [hardware-sim-inventory.md](features/hardware-sim-inventory.md) | API `/hardware-stock`; location = **sites** (not warehouses / client inventory) |
| O2 Warranty/RMA | done | [warranty-rma.md](features/warranty-rma.md) | |
| O3 Support tickets | done | [support-tickets.md](features/support-tickets.md) | |
| O4 Branches | done | [branches-depots.md](features/branches-depots.md) | Explicit `branches`; membership; list scope; `sites.branch_id` link |
| O5 Custom roles | done | [custom-roles.md](features/custom-roles.md) | Permission catalog; enforce on write surfaces |
| O6 Maintenance depth | done | [maintenance-depth.md](features/maintenance-depth.md) | Templates, vendors, lines, approvals, reminders (API ticker) |
| O7 Driver docs/reminders | done | [driver-profile-docs.md](features/driver-profile-docs.md) | |
| O8 Job templates/import | done | [dispatch-ops.md](features/dispatch-ops.md) | Materialize/import via CreateJob; no new event types |
| O9 Catalogue metadata | done | [hardware-catalogue-metadata.md](features/hardware-catalogue-metadata.md) | Extends `/device-models`; entitlement `hardware_catalog` |
| O10 Branding/saved views | done | [org-branding-saved-views.md](features/org-branding-saved-views.md) | `org_branding` + `saved_views` (Professional+) |
| O11 Soft delete/retention UI | done | [soft-delete-retention.md](features/soft-delete-retention.md) | `data_governance` (Enterprise); prune-telemetry per-tenant |
| O12 Vertical registry | optional | — | Registry stub only; **full dual plan:** [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md) |

Update status in place: `planned` → `doing` → `done`.

---

## 9. Relationship to other plans

```text
go-live / SaaS trust     →  billing, legal, staging   (go-live-*.md)
commercial-expansion     →  reliability, tracking, i18n, install, fuel analytics  (done/in progress)
ops-crud-commercial-expansion (this file)  →  inventory, warranty, support, branches, maintenance depth
event/sensor roadmap     →  scoring, cold-chain, probes, immobilize, route opt
```

These tracks are intentionally **orthogonal**: Field Ops Package can ship while ingest/workers stay frozen for a release.
