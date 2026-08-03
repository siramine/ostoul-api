# Feature: Fleet Reliability Center (MVP)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-03 |
| **Updated** | 2026-08-03 |
| **Related ADRs** | ADR-0001 (Traccar ingest-only), vehicle current-state |

## Goal / problem statement

Give fleet operators a customer-safe view of vehicle and device health (online / stale / offline, last GPS, last device message) so they can trust live data and reduce support noise.

## Scope

### In scope

- `GET /api/v1/reliability/summary` and `GET /api/v1/reliability/vehicles`
- Optional diagnostic columns on `vehicle_current_state` (null-safe)
- `device_diagnostic_events` table (for later timeline writes)
- Entitlement `reliability` on Professional and Enterprise
- Web screen `/reliability` under Operations

### Out of scope (next slices)

- Recommendation engine / likely-cause actions
- Diagnostic timeline UI and writers
- Internal platform health (outbox / Kafka lag) exposed to tenants
- Attribute extraction from Traccar into diag columns

## Dependencies

- Domains: `vehicle_current_state`, `devices`, `vehicles`, billing entitlements
- External systems: none new
- Feature docs: `vehicle-current-state.md`, `ops-exception-board.md`

## API changes

- Endpoints: `GET /reliability/summary`, `GET /reliability/vehicles?presence=&q=&page=&pageSize=`
- Auth: JWT Viewer+; entitlement `reliability`
- Tenant: `X-Org-Id` / membership override

## Database changes

- Migration `000032_reliability_diagnostics.sql`
- Columns: `ext_power`, `battery_pct`, `gsm_signal`, `satellites`, `gps_accuracy_m`, `diag_updated_at`
- Table: `device_diagnostic_events`
- Devices: `expected_interval_sec`, `last_config_at`

## Event changes

- None (read model only)

## UI changes

- `ReliabilityView` at `/reliability`
- Nav item Operations → Reliability
- Plan-required empty state when entitlement missing

## Edge cases

- Vehicles without `vehicle_current_state` count as offline
- Online past `stale_after` evaluated as stale at read time (matches overview)
- Null diagnostic fields render as "—"

## Rollout plan

- Feature flag: plan entitlement only
- Migration strategy: additive nullable columns
- Monitoring: HTTP metrics via existing middleware
- Rollback: drop routes; columns can remain

## Acceptance criteria

1. Summary counts match tenant vehicles only
2. Stale filter lists effective-stale vehicles
3. Other tenants never appear
4. Starter plan → 403 `plan_required`
5. No Kafka / outbox / Traccar hostnames in responses
