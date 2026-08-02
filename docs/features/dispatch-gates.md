# Feature: Dispatch Gates

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |

## Goal / problem statement

Assignment must refuse vehicles/drivers that are not safe/legal to run.

## Scope

- `dispatch.CanAssign` blockers: expired compliance, blocking WO, OOS DVIR, maintenance/retired vehicle
- Soft warn: outside driver shift; odometer past WO `odometer_due` (checked at assign time)
- `POST /vehicles/{id}/schedule-service` → work order
- WO fields: odometer_due, meter_interval_km, blocks_dispatch
