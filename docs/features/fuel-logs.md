# Feature: Fuel Logs

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |

## Goal / problem statement

Capture refill cost/volume for daily cost control; optional trailer hitch and light shift roster.

## Scope

- `fuel_logs` + `POST /fuel-logs`
- Vehicle hitch asset (`hitch_asset_id` / job.asset_id)
- `driver_shifts` soft gate on assign
- Event `fuel.logged`
