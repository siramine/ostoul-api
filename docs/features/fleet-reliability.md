# Feature: Fleet Reliability Center (MVP)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-03 |
| **Updated** | 2026-08-04 |
| **Related ADRs** | ADR-0001 (Traccar ingest-only), vehicle current-state |
| **Follow-on** | [diagnostic-timeline.md](diagnostic-timeline.md) (R8) |

## Goal / problem statement

Give fleet operators a customer-safe view of vehicle and device health (online / stale / offline, last GPS, last device message) so they can trust live data and reduce support noise.

## Scope

### In scope

- `GET /api/v1/reliability/summary`, `GET /api/v1/reliability/vehicles`, `GET /api/v1/reliability/vehicles/{id}`
- Diagnostic extract into `vehicle_current_state` when position attrs present
- Recommendation codes (stale / power / GSM) surfaced to the web UI
- Entitlement `reliability` on Professional and Enterprise
- Web screen `/reliability` under Operations

### Out of scope (next slices)

- Likely-cause action execution (reboot / support notes)
- Internal platform health (outbox / Kafka lag) exposed to tenants

### Follow-on (R8)

- Diagnostic event writes + `GET .../vehicles/{id}/timeline` — see `diagnostic-timeline.md`

## Dependencies

- Domains: `vehicle_current_state`, `devices`, `vehicles`, billing entitlements
- External systems: none new
- Feature docs: `vehicle-current-state.md`, `ops-exception-board.md`, `diagnostic-timeline.md`

## API changes

- Endpoints: `GET /reliability/summary`, `GET /reliability/vehicles?presence=&q=&page=&pageSize=`, `GET /reliability/vehicles/{id}`
- Auth: JWT Viewer+; entitlement `reliability`
- Tenant: `X-Org-Id` / membership override

## Database changes

- Migration `000032_reliability_diagnostics.sql`
- Columns: `ext_power`, `battery_pct`, `gsm_signal`, `satellites`, `gps_accuracy_m`, `diag_updated_at`
- Table: `device_diagnostic_events`
- Devices: `expected_interval_sec`, `last_config_at`

## Event changes

- None (read model only for MVP summary/list)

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
