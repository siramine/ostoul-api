# Feature: Hardware lifecycle analytics (COMP-14)

| Field | Value |
|-------|-------|
| **Status** | done |
| **Owner** | platform |
| **Created** | 2026-08-23 |
| **Updated** | 2026-08-23 |
| **Wave** | Competitive Wave 2 — COMP-14 (W2-07) |
| **Related** | [device-installation-workflow.md](device-installation-workflow.md) · [hardware-sim-inventory.md](hardware-sim-inventory.md) · [warranty-rma.md](warranty-rma.md) · [hardware-catalogue-metadata.md](hardware-catalogue-metadata.md) · [reliability-support-loop.md](reliability-support-loop.md) · [ota-real.md](ota-real.md) · [competitive-implementation-plan.md](../competitive-implementation-plan.md) (W2-07) |

## Goal / problem statement

Field ops already run installs, stock moves, warranty/RMA, OTA, and reliability triage — but operators cannot answer basic fleet-hardware questions without clicking through five screens:

- How many devices moved from **stock → installed → active → RMA** this month?
- Which installs **failed** or took longest to reach first GPS fix?
- Which **SIMs** are assigned but linked devices are stale/offline (proxy “usage” risk)?
- What **accessories** (fuel probe, temp sensor, door I/O) are installed on which vehicles?

COMP-14 adds a **read-mostly analytics + registry layer** on existing tables — no second inventory system, no carrier billing integration, no mobile installer fork.

## Locked decisions

| # | Decision |
|---|----------|
| **D1** | Lifecycle is **derived** from existing rows (`hardware_stock_items`, `installation_sessions`, `devices`, `device_assignments`, `device_warranties`, `rma_cases`, `vehicle_current_state`) — no duplicate “lifecycle state machine” table in v1. |
| **D2** | Primary entitlement for the hub → **`hardware_stock`** (Pro+). Optional sections omitted when sibling entitlements missing (`install_workflow`, `warranty`, `ota`, `reliability`) — not 403 for whole payload (mirror COMP-03 ops-context). |
| **D3** | **No new billing SKU** — reuse `hardware_stock`, `install_workflow`, `warranty`, `ota`, `hardware_catalog`. |
| **D4** | **SIM “usage” alerts** = operational heuristics only (assigned SIM + stale/offline device, orphan SIM, unlinked in-stock SIM aging). No carrier API, no MB quotas, no invoice import in COMP-14. |
| **D5** | **Accessory registry** = tenant rows linking `deviceId` and/or `vehicleId` to a catalogue accessory type + optional serial/notes — not runtime enforcement of compatibility rules (those stay documentary on `device_models`). |
| **D6** | Per-device **timeline** is a merged read model (stock transitions via `updated_at`+status, install sessions, assignments, RMA, latest OTA row) — not a new event-sourced `lifecycle_events` table in v1. |
| **D7** | Web: one **Hardware lifecycle** hub under Integrations (not a new sidebar product). Deep links to Install, Stock, RMA, Reliability, Device detail. en / fr / ar. |
| **D8** | Traccar boundary unchanged — ingest-only; lifecycle reads Postgres + VCS only. |
| **D9** | Out of scope: COMP-05b, COMP-15+, school hardware, native Installer/Manager UX, automated RMA/ticket creation, carrier SIM billing, full warehouse WMS, rewriting telemetry on device swap. |

## Scope

### In scope

1. **Tenant lifecycle rollup** — funnel counts + 7d/30d window: stock on hand, installs started/completed (pass/fail), devices active (assigned + online/stale/offline split), open RMA, warranty expiring ≤30d.
2. **Per-device lifecycle read** — `GET …/devices/{id}/lifecycle`: current stage, linked stock row, last install, assignment history tail, warranty/RMA hints, last OTA state.
3. **SIM health alerts** — list + rollup: `orphan_assigned`, `device_stale`, `device_offline`, `in_stock_aging` (configurable day threshold, default 90).
4. **Accessory registry** — CRUD `device_accessories` (type from fixed enum + optional `deviceModelId` ref); list by device/vehicle/tenant.
5. **Web hub** — rollup cards, funnel strip, top failing installs, SIM alert table, accessory list/manage sub-panel; entitlement-aware empty states.
6. OpenAPI + `api/implemented.md` + entitlement matrix note + competitive §9 COMP-14 tracking.

### Out of scope

- Carrier SIM data-usage APIs or spend reconciliation
- Kafka workers / new domain events (audit on accessory CRUD only)
- Automatic lifecycle stage writes (stages are computed)
- Accessory runtime gating on assign/install (documentary only)
- Cross-tenant hardware analytics
- `ostoul-installer` native lifecycle dashboard (may consume read APIs later)
- Position/trip rewrite on RMA replace (existing warranty semantics)

## Dependencies

- Domains: `internal/inventory`, `internal/installations`, `internal/devices`, `internal/warranty` (or rma package), `internal/reliability`, `internal/ota` (read), `internal/vehicles`
- Feature docs: [hardware-sim-inventory.md](hardware-sim-inventory.md), [device-installation-workflow.md](device-installation-workflow.md), [warranty-rma.md](warranty-rma.md), [reliability-support-loop.md](reliability-support-loop.md), [hardware-catalogue-metadata.md](hardware-catalogue-metadata.md), [ota-real.md](ota-real.md)
- Entitlements: `hardware_stock` (hub), optional sections: `install_workflow`, `warranty`, `ota`, `reliability`
- DB: existing tables above; new `device_accessories` only

## API changes

| Method | Path | Purpose | Slice |
|--------|------|---------|-------|
| GET | `/api/v1/hardware-lifecycle/summary` | Tenant rollup `?days=7\|30` (default 7) | A |
| GET | `/api/v1/hardware-lifecycle/devices/{id}` | Per-device lifecycle timeline + current stage | B |
| GET | `/api/v1/hardware-lifecycle/sim-alerts` | Heuristic SIM rows `?kind=` filter | C |
| GET | `/api/v1/hardware-lifecycle/accessories` | List accessories `?deviceId=&vehicleId=` | D |
| POST | `/api/v1/hardware-lifecycle/accessories` | Create accessory row | D |
| PATCH | `/api/v1/hardware-lifecycle/accessories/{id}` | Update notes/serial/removedAt | D |
| DELETE | `/api/v1/hardware-lifecycle/accessories/{id}` | Soft-remove (set `removedAt`) | D |

**Auth / tenant:** Viewer+ with `hardware_stock` for all routes. Summary/timeline **omit** install/RMA/OTA blocks when entitlement missing (empty arrays / null), not 403. Accessory writes: Dispatcher+ (same as stock mutations). Cross-tenant IDs → 404.

### Summary model (`GET /hardware-lifecycle/summary`)

| Field | Notes |
|-------|-------|
| `days` | 7 or 30 |
| `asOf` | Server UTC |
| `stock` | `{ itemsByStatus, simsByStatus }` from stock tables |
| `installs` | When `install_workflow`: `{ started, completed, passed, failed }` in window |
| `fleet` | `{ assignedDevices, online, stale, offline, unassignedDevices }` from devices + VCS |
| `rma` | When `warranty`: `{ open, openedInWindow, closedInWindow }` |
| `warranty` | When `warranty`: `{ active, expiringSoon }` (≤30d) |
| `simAlerts` | `{ total, byKind }` counts |
| `topFailedInstalls[]` | Up to 10 `{ sessionId, deviceId, vehicleId?, finishedAt }` when install entitled |
| `honesty` | Static: stages derived from ops data; SIM alerts are connectivity heuristics not carrier usage |

### Per-device lifecycle model

| Field | Notes |
|-------|-------|
| `deviceId` | |
| `stage` | `in_stock` \| `installing` \| `active` \| `rma_open` \| `retired` (computed priority) |
| `stockItem` | Linked `hardware_stock_items` row if any |
| `sim` | Linked SIM row if any |
| `lastInstall` | Latest `installation_sessions` row |
| `assignments[]` | Last 5 from `device_assignments` |
| `warranty` | Active warranty if any |
| `openRma` | Open RMA if any |
| `lastOta` | Latest `ota_campaign_devices` row if `ota` entitled |
| `accessories[]` | Registry rows for device/vehicle |
| `presence` | From VCS when vehicle linked |

### SIM alert kinds

| Kind | Rule |
|------|------|
| `orphan_assigned` | SIM `status=assigned` but `device_id` null or device unassigned |
| `device_stale` | SIM linked to device whose vehicle presence = stale |
| `device_offline` | SIM linked to device whose vehicle presence = offline |
| `in_stock_aging` | SIM `status=in_stock` and `created_at` older than threshold (default 90d) |

### Accessory model

```json
{
  "id": "dac_…",
  "deviceId": "dev_…",
  "vehicleId": "veh_…",
  "accessoryType": "fuel_probe",
  "label": "DNK probe #2",
  "serial": "…",
  "deviceModelId": "seed_dm_fmc130",
  "installedAt": "…",
  "removedAt": null,
  "notes": ""
}
```

`accessoryType` enum (fixed): `fuel_probe`, `temp_sensor`, `door_sensor`, `io_expander`, `camera`, `can_adapter`, `other`. Max **200** active accessories per tenant.

## Database changes

- **`device_accessories`** — `id`, `tenant_id`, `device_id?`, `vehicle_id?`, `accessory_type`, `label`, `serial`, `device_model_id?`, `installed_at`, `removed_at?`, `notes`, timestamps; check at least one of device/vehicle set
- Partial unique: none (multiple fuel probes allowed with distinct serial/label)
- Indexes: `(tenant_id, device_id)`, `(tenant_id, vehicle_id)`, `(tenant_id, accessory_type)` where `removed_at IS NULL`
- Migration `000105_hardware_lifecycle_analytics.sql` (confirm next free at implement time)
- **No changes** to stock/install/warranty/RMA tables in v1

Optional follow-on (not COMP-14): `hardware_stock_transitions` audit table if `updated_at`+status proves insufficient for timeline accuracy.

## Event changes

None required. Audit on accessory CRUD: `hardware.accessory.create|update|delete`.

## UI changes (ostoul-web)

| Surface | Change |
|---------|--------|
| Integrations → **Hardware lifecycle** | New view: rollup cards (7d/30d), funnel strip, SIM alerts table, top failed installs |
| Device detail / list row action | “Lifecycle” drawer or navigate to per-device timeline |
| Hardware stock | Link to lifecycle hub; surface existing `/hardware-stock/summary` counts in hub |
| Accessory registry | Sub-panel or tab on lifecycle hub: list + create/edit (FormSpec pattern) |
| Reliability | Optional deep link from vehicle ops-context → device lifecycle |
| i18n | en / fr / ar; honesty captions for SIM heuristics |

Match existing patterns: `PageHeader`, `Panel`, `SegmentedControl` (7d/30d), `statsGrid`, `DataTable`, `views.module.css`.

## Edge cases

- Starter / no `hardware_stock` → **403** `plan_required` on all `/hardware-lifecycle/*` routes.
- Tenant with stock but no install entitlement → summary `installs` null; failed-install list omitted.
- Device with no stock row (legacy provisioned device) → stage from assignments + VCS only.
- Multiple open install sessions per device → `stage=installing`; timeline lists all active.
- RMA `replace` → timeline shows both devices; stage `rma_open` until case closed.
- SIM linked to device on unassigned vehicle → `orphan_assigned` or `device_offline` as appropriate.
- Accessory with only `vehicleId` (vehicle-level probe) → listable; PATCH cannot clear both device and vehicle.
- Deleted device/vehicle → accessory list hides or shows orphaned with 404 on detail link.

## Rollout plan

1. **Slice A — Summary rollup API** — `internal/hardwarelifecycle` package; SQL over stock/install/devices/VCS/RMA; tests; OpenAPI.
2. **Slice B — Per-device lifecycle API** — timeline merge + stage computation; tests.
3. **Slice C — SIM alerts API** — heuristic queries + `byKind` counts; honesty string; tests.
4. **Slice D — Accessory registry** — migration + CRUD; entitlement + audit; tests.
5. **Slice E — ostoul-web hub** — nav item, rollup UI, SIM table, accessory panel, per-device drawer; i18n.
6. **Slice F — Docs closure** — `api/implemented.md`, entitlement matrix, competitive §9 COMP-14 **done**, features README, this doc → `done`.

- Feature flag: none (entitlement gates only)
- Rollback: drop routes + `device_accessories`; stock/install/RMA unaffected

## Acceptance (COMP-14 exit)

- [x] Tenant summary returns stock funnel, install pass/fail (when entitled), fleet presence split, RMA/warranty counts (when entitled)
- [x] Per-device lifecycle shows computed stage + merged timeline; deep links resolve
- [x] SIM alerts list orphan/stale/offline/aging rows with honesty caption (not labeled “data usage”)
- [x] Accessory CRUD works; list filters by device/vehicle; max 200 enforced
- [x] Starter 403 on lifecycle routes; Pro+ with `hardware_stock` succeeds
- [x] Web hub shipped en/fr/ar; 7d/30d toggle on rollup
- [x] Competitive COMP-14 / W2-07 marked done; COMP-05b / COMP-15+ untouched

## Open questions

- **Q1:** Nav id `hardwareLifecycle` under Integrations vs extend `hardwareStock` with tabs? **Default:** dedicated hub view + keep stock list as operational CRUD (D7).
- **Q2:** Stage priority when install in progress AND RMA open? **Default:** `rma_open` wins (replacement trumps field work).
- **Q3:** Persist stock transition history for exact timeline? **Default:** defer; use `installation_sessions` + `device_assignments` + status timestamps in v1.
- **Q4:** Gate accessory writes on `hardware_catalog`? **Default:** no — `hardware_stock` write role is enough; catalogue remains SKU docs.

## Status notes

- Slices A–F shipped (api + web + docs). Routes live under `/hardware-lifecycle/*`; gated on `hardware_stock`.
