# Feature: DVIR Checklists

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |

## Goal / problem statement

Drivers need pre-trip inspections that can mark a vehicle out of service and block dispatch.

## Scope

- Templates + submissions + defects
- Severity `out_of_service` → `blocks_dispatch`
- Events `dvir.submitted`, `dvir.failed`
- Web: Pre-trip DVIR from job detail and vehicle entity actions
- Odometer threshold worker can open blocking work orders (related gate path)
