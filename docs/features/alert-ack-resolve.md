# Feature: Alert Acknowledge / Resolve

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | |

## Goal / problem statement

Dispatchers need to acknowledge, resolve, and assign alerts from the console against Postgres-backed alert rows.

## Scope

### In scope

- List/get alerts
- Acknowledge / resolve mutations
- Bulk acknowledge / bulk resolve
- Assign alert to a user

### Out of scope

- Full alert rule DSL
- Realtime alert stream

## Dependencies

- Domains: alerts, auth
- External: Postgres

## API changes

- `/api/v1/alerts` family (including bulk and assign)

## Database changes

- `alerts` (and related) via migrate/seed

## Event changes

- None for ack/resolve/assign today

## UI changes

- AlertsView actions

## Edge cases

- Double-ack
- Resolve without ack

## Rollout plan

- `make seed` for demo alerts

## Open questions

- Assignment model vs free-text assignee
