# Entitlement → routes matrix (IPC W12)

**Status:** current  
**Updated:** 2026-08-12  
**Source of truth:** `internal/billing/billing.go` (`PlanEntitlements`) + `internal/transport/http/v1/entitlement_gates.go` (`EntitlementPathGates`) + handler `requireEntitlement` / `with*Ent` / `requireDispatch`.

Locked default **D12:** enforce sold add-ons **and** core `fleet` / `alerts` / `trips` / `dispatch` (all paid plans include the core four — consistency over “soft by design”).

## Plan membership (summary)

| Flag | Starter | Professional | Enterprise |
|------|---------|--------------|------------|
| `fleet`, `alerts`, `trips`, `dispatch`, `onboarding` | ✓ | ✓ | ✓ |
| Pro+ sold add-ons (exports, api_keys, analytics, reliability, tracking_links, scheduled_reports, fuel_analytics, install_workflow, hardware_stock, warranty, support, maintenance_depth, driver_compliance, dispatch_ops, hardware_catalog, org_branding, saved_views, rental, school_transport, cold_chain, construction, waste, field_service) | — | ✓ | ✓ |
| Enterprise-only (`sso`, `ota`, `gdpr`, `branches`, `custom_roles`, `data_governance`, `immobilize`, `driver_safety`) | — | — | ✓ |

`driver_safety` is enforced on Enterprise for IPC W4 safety + coaching routes.

## Core (D12)

| Entitlement | Route families / handlers | Enforcement |
|-------------|---------------------------|-------------|
| `fleet` | `/fleets`, `/vehicles`, `/devices`, `/vehicles/positions`, `/stream/positions`, `/ws/fleet`, `/map/cities`, `/geofences`, `/assets` | `with*Ent(EntitlementFleet, …)` in `handler.go` `routes()` |
| `alerts` | `/alerts`, `/alert-rules`, `/stream/alerts` | `with*Ent(EntitlementAlerts, …)` |
| `trips` | `/trips`, `/trips/{id}` (+ route/events/series) | `with*Ent(EntitlementTrips, …)` |
| `dispatch` | `/jobs*`, `/drivers/me/jobs`, `/ops/exceptions`, `/ops/can-assign`, `/dvir*`, `/fuel-logs`, `/driver-shifts` | `requireDispatch` → `requireEntitlement(…, EntitlementDispatch)` (+ service nil check). Includes `POST /jobs/{id}/optimize` (+ `/apply`) |

## Sold add-ons

| Entitlement | Route families | Enforcement |
|-------------|----------------|-------------|
| `analytics` | `/overview/*`, `/analytics/hub/*`, `/analytics/maintenance-costs` | `requireEntitlement` in overview/handlers |
| `exports` | `/exports` | `requireEntitlement` |
| `api_keys` | `/api-keys`, `/integrations/hub/*`, `/integrations/api-key-templates` | `requireEntitlement` |
| `sso` | `/sso/connections`, SSO login JIT | `requireEntitlement` / identity |
| `ota` | `/ota/campaigns*` | `requireEntitlement` |
| `gdpr` | `/gdpr/requests*` | `requireEntitlement` |
| `reliability` | `/reliability/*` | `requireEntitlement` |
| `tracking_links` | job tracking-links + revoke; `/portal/settings`; share analytics (COMP-13) | `requireEntitlement` (+ `requireDispatch` on job-scoped) |
| `scheduled_reports` | `/report-schedules`, `/report-runs` | `requireEntitlement` |
| `fuel_analytics` | `/fuel/analytics/*`, `/fuel/probe/*`, `/fuel/imports*`, supplier-mappings | `requireEntitlement` |
| `onboarding` | `/onboarding*` | `requireEntitlement` |
| `install_workflow` | `/installations*` | `requireInstall` |
| `hardware_stock` | `/hardware-stock/*`, `/hardware-lifecycle/*` | `requireHardwareStock` |
| `warranty` | `/warranties`, `/rma` | `requireWarranty` |
| `support` | `/support/tickets*` | `requireSupport` |
| `branches` | `/branches*`, `/me/branches` | `requireBranches` |
| `custom_roles` | `/roles*`, `/permissions`, `/governance/*` | `requireCustomRoles` / `requireGovernance` |
| `maintenance_depth` | `/maintenance/vendors|templates|hour-schedules|pm-due|fault-triage|…`, compliance doc-types/reminders | `requireMaintenanceDepth` |
| `driver_compliance` | driver documents/training/incidents, reminder-settings, `/compliance/workspace/*` | `requireDriverCompliance` |
| `dispatch_ops` | `/dispatch/templates|schedules|failure-reasons`, `/dispatch/jobs/import` | `requireDispatchOps` |
| `hardware_catalog` | device create/update when `catalogDepth` | conditional `requireEntitlement` |
| `org_branding` | org logo / branding patch | `requireEntitlement` |
| `saved_views` | `/saved-views` | `requireEntitlement` |
| `data_governance` | `/retention-settings`, soft-delete include/restore paths | `requireDataGovernance` |
| `rental` | `/rental/*` | `requireRental` |
| `school_transport` | `/school/*` (org + parent) | `requireSchool` / parent gate |
| `immobilize` | `/immobilize/*` | `requireImmobilize` |
| `driver_safety` | `/drivers/{id}/safety*`, `/safety/*`, `/coaching*` | `requireEntitlement` in driver safety handlers |
| `cold_chain` | `/cold-chain/*`, `POST /jobs/{id}/cold-chain-profile`, `GET /jobs/{id}/cold-chain` | `requireColdChain` |
| `construction` | `/construction/*` | `requireConstruction` |
| `waste` | `/waste/*` (O13 WM1–WM3 — contracts, routes, stops, runs/progress, service/skip, misses) | `requireWaste` |
| `field_service` | `/field-service/*` (O13 FS1–FS3 + COMP-13 proof-pack-templates — presets, board, tracking-link defaults, proof-pack, SLA report; core `/jobs*` stay on `dispatch`) | `requireFieldService` |

## Intentionally ungated (not sold flags)

Auth/billing/org membership, basic `/drivers` CRUD (non-compliance), core compliance docs list, inbox/notifications, audit/DLQ admin, public tracking tokens, health/ready.

## Tests / CI

- `EntitlementPathGates` registry + `TestEntitlementPathGatesDenyCoverage` (deny one flag → probe 403).
- `TestSoldAddonStarterVsProDenial` table (starter 403; pro/ent not `plan_required`).
- `TestCoreEntitlementsDeniedWhenMissing` for `fleet`/`alerts`/`trips`/`dispatch`.
- `TestGatedRouteRegistrationLint` — fleet/alerts/trips registrations must use `with*Ent`; `requireDispatch` must reference `EntitlementDispatch`.

Related: [implemented.md](implemented.md) · [incomplete-present-closure-plan.md](../incomplete-present-closure-plan.md) W12.
