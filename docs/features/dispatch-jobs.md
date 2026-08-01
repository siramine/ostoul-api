# Feature: Dispatch Jobs

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Dispatchers need a first-class job lifecycle (create → assign → progress → complete) beyond vehicle↔driver assignment so daily work is tracked in Ostoul instead of spreadsheets/chat.

## Scope

### In scope

- Jobs domain under `internal/dispatch`
- Status machine: draft → unassigned → assigned → in_progress → completed|failed; cancel from draft/unassigned/assigned
- Assign vehicle + driver; optional sync of vehicle.driver_id
- Timeline (`job_events`); outbox events `job.created`, `job.assigned`, `job.status_changed`
- `GET /drivers/me/jobs` for Driver role via `users.driver_id`
- Web: Jobs list + detail; Driver My Jobs

### Out of scope

- External routing; customer billing; native mobile

## Dependencies

- Domains: auth/RBAC, vehicles, drivers (catalog), notifications, outbox
- External: Postgres

## API changes

- `/jobs`, `/jobs/{id}`, `/jobs/{id}/assign`, `/jobs/{id}/status`, `/jobs/{id}/timeline`, `/drivers/me/jobs`

## Database changes

- Migration `000020_dispatch_jobs.sql`: `jobs`, `job_events`; `users.driver_id`

## Event changes

- `job.created`, `job.assigned`, `job.status_changed`

## UI changes

- Operations → Jobs; Driver workspace My Jobs

## Edge cases

- Invalid status transition → 400
- Assign blockers (gates) → 409 with checklist (see dispatch-gates)
- Driver may only mutate own jobs
