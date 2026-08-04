# Feature: Device Installation Workflow (MVP)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-04 |
| **Updated** | 2026-08-04 |
| **Related ADRs** | ADR-0001 (Traccar ingest-only) |

## Goal / problem statement

Give field technicians a guided checklist to install and verify a GPS device on a vehicle (IMEI → assign → comms → GPS → power → ignition → photos → pass/fail), producing an HTML install report for support and customer onboarding.

## Scope

### In scope

- `installation_sessions` table and checklist JSONB
- CRUD-ish APIs under `/api/v1/installations`
- Assign via existing `devices.Assign` with reason `installation:<sessionId>`
- Signal refresh from `vehicle_current_state` / device state
- Multipart evidence photos; HTML report in storage
- Entitlement `install_workflow` on Professional and Enterprise
- Web screen `/install` with large touch targets

### Out of scope (next slices)

- PDF report
- Dedicated Installer RBAC role
- Native mobile app
- Automated Traccar configure as a required step

## Dependencies

- Domains: `devices`, `vehicles`, `vehicle_current_state`, billing entitlements, storage
- External systems: none new

## API changes

- Auth: JWT Viewer+ for reads; Write for mutations; entitlement `install_workflow`
- Tenant: `X-Org-Id` / membership override

## Database changes

- Migration `000037_installation_sessions.sql`

## Event changes

- None (uses existing device assignment path)

## UI changes

- `InstallView` at `/install` (+ `/install/:sessionId`)
- Nav item Integrations → Install
- Device action “Start installation”
- Plan-required empty state when entitlement missing

## Edge cases

- Missing ext_power / ignition never 500; manual confirm allowed
- Pass requires ≥1 photo; fail does not
- Other tenant sessions never appear

## Acceptance criteria

1. Professional can create → start → complete pass/fail
2. Starter plan → 403 `plan_required`
3. Assign writes `device_assignments` history
4. Null diagnostics do not error
5. Completed session has downloadable HTML report when storage configured
