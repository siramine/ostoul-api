# Feature: Dispatch Jobs

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-14 |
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

- Multi-vehicle VRP / capacity solver; customer billing; native mobile
- Live traffic ETAs (OSRM free-flow only — see [osrm-routing.md](osrm-routing.md))

## Dependencies

- Domains: auth/RBAC, vehicles, drivers (catalog), notifications, outbox
- External: Postgres; optional OSRM via `OSTOUL_OSRM_URL` for ETAs / optimize / assign assist

## API changes

- `/jobs`, `/jobs/{id}`, `/jobs/{id}/assign`, `/jobs/{id}/status`, `/jobs/{id}/timeline`, `/drivers/me/jobs`
- `GET /jobs/{id}/route` — planned road geometry (R2)
- `POST /jobs/{id}/optimize` — suggest better stop order (R5); optional `apply=true`
- `POST /jobs/{id}/optimize/apply` — confirm reorder (R5); optional `Idempotency-Key`
- `GET /ops/can-assign?jobId=` — optional `roadEtaSec` when routing up (R5)
- `GET/PATCH /dispatch/settings` — detour alert opt-in (R6; default off) + COMP-10 `routeCostPerKm`

## Database changes

- Migration `000020_dispatch_jobs.sql`: `jobs`, `job_events`; `users.driver_id`
- Migration `000083_dispatch_detour_settings.sql`: `dispatch_tenant_settings`, `dispatch_detour_off`

## Event changes

- `job.created`, `job.assigned`, `job.status_changed` (complete may include planned/actual distance meters — free-flow / GPS, not traffic)
- `route.deviated` when tenant enables detour alerts (R6)

## UI changes

- Operations → Jobs; Driver default landing is My Jobs with narrowed ops nav (Jobs/Inbox/Map/Exceptions)
- Late-stop badge on Jobs; Overview active-jobs strip for dispatchers
- Hitch/DVIR/schedule-service wired from vehicle + job actions
- Driver entity: Jobs / Messages / Activity tabs load live jobs + messages (open job deep-link)
- Vehicle entity: Jobs tab + hitch asset on overview
- Job detail: “Suggest better order” (OSRM free-flow; confirm before apply)
- **COMP-10b:** full-page create/edit at `/jobs/new` and `/jobs/:id/edit` with N ordered stops + optional vehicle/driver — see [job-editor-multistop.md](job-editor-multistop.md)
- Dispatch → **Dispatch settings** (detour alerts + route cost/km); Trips moved under Fleet

## Edge cases

- Invalid status transition → 400
- Assign blockers (gates) → 409 with checklist (see dispatch-gates); warn-only (outside shift) still assigns
- Status/POD accept `Idempotency-Key`
- Driver may only mutate own jobs
