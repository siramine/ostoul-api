# Feature: Alert Acknowledge / Resolve

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
| **Related ADRs** | |

## Goal / problem statement

Dispatchers need to acknowledge and resolve alerts from the console. Scaffold list/get/ack/resolve endpoints matching ostoul-web flows.

## Scope

### In scope

- List/get alerts
- Acknowledge / resolve mutations

### Out of scope

- Rule engine
- Bulk operations
- Realtime alert stream

## Dependencies

- Domains: alerts, auth

## API changes

- `/api/v1/alerts` family

## Database changes

- None yet

## Event changes

- Future: `alert.acknowledged`, `alert.resolved`

## UI changes

- AlertsView actions

## Edge cases

- Double-ack
- Resolve without ack

## Rollout plan

- Memory seed alert for demo

## Open questions

- Assignment model vs free-text assignee
