# Feature: Fleet Reliability Center (MVP)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-03 |
| **Updated** | 2026-08-12 |
| **Related ADRs** | ADR-0001 (Traccar ingest-only), vehicle current-state |
| **Follow-on** | [diagnostic-timeline.md](diagnostic-timeline.md) (R8); IPC W6 device signal map (done) |

## Goal / problem statement

Give fleet operators a customer-safe view of vehicle and device health (online / stale / offline, last GPS, last device message) so they can trust live data and reduce support noise.

## Scope

### In scope

- `GET /api/v1/reliability/summary`, `GET /api/v1/reliability/vehicles`, `GET /api/v1/reliability/vehicles/{id}`
- Diagnostic extract into `vehicle_current_state` when position attrs present
- Canonical Traccar attribute aliases → `ext_power`, `battery_pct`, `gsm_signal`, `satellites`, `gps_accuracy_m` (IPC W6)
- Recommendation codes (stale / power / GSM) surfaced to the web UI
- Entitlement `reliability` on Professional and Enterprise
- Web screen `/reliability` under Operations
- Device list/detail Connectivity reads the same VCS fields (`signal` / `battery` / `extPower` / `diagUpdatedAt`); null → "—"

### Out of scope (next slices)

- Likely-cause action execution (reboot / support notes)
- Internal platform health (outbox / Kafka lag) exposed to tenants
- Low-battery diagnostic events (W8 `battery_low` / `ext_power_lost` rules evaluate VCS/attrs; dedicated diagnostic timeline events remain optional)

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
- Reliability rows include `diagUpdatedAt` when VCS has diagnostics
- `GET /devices` and `GET /devices/{id}` attach the same VCS diagnostics as `signal`, `battery`, `extPower`, `diagUpdatedAt` (never invented client-side)

## Database changes

- Migration `000032_reliability_diagnostics.sql`
- Columns: `ext_power`, `battery_pct`, `gsm_signal`, `satellites`, `gps_accuracy_m`, `diag_updated_at`
- Table: `device_diagnostic_events`
- Devices: `expected_interval_sec`, `last_config_at`

## Attribute map (IPC W6)

Position `attributes` → VCS (first matching key wins). Implemented in `internal/vehicles/postgres/state.go` (`diagnosticValues`).

| VCS column | Aliases (popular) |
|------------|-------------------|
| `battery_pct` | `batteryLevel`, `battery_pct`, `batteryPercent`, `battery_level`, `io113` (Teltonika). **Not** Traccar `battery` (volts). |
| `gsm_signal` | `gsm_signal`, `gsmSignal`, `gsm`, `signal`, `rssi`, `io21` |
| `ext_power` | `ext_power`, `external_power`, `extPower`, `charge`; else `power` / `io66` / `ext_voltage` ≥ 6 V → true |
| `satellites` | `satellites`, `satellite_count`, `sat`, `satVisible` |
| `gps_accuracy_m` | `gps_accuracy_m`, `gps_accuracy`, `accuracy` (not HDOP) |

Golden unit coverage: Teltonika FMC/FMB (canonical + raw io), Queclink GL300, Concox/Jimi gt06, OsmAnd / Traccar Client, voltage-only battery must not become %.

## Event changes

- None (read model only for MVP summary/list)

## UI changes

- `ReliabilityView` at `/reliability` — power/battery/GSM show "—" when null; `diagUpdatedAt` column
- Device detail **Connectivity** tab — always shows External power / Signal / Battery / Diagnostics updated (null → "—"); values from device API VCS attach only
- Nav item Operations → Reliability
- Plan-required empty state when entitlement missing

## Edge cases

- Vehicles without `vehicle_current_state` count as offline
- Online past `stale_after` evaluated as stale at read time (matches overview)
- Null diagnostic fields render as "—"
- Devices without assigned vehicle / VCS row leave signal/battery null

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
6. With attrs present, Reliability + device Connectivity show real values; without attrs, no fabricated %
