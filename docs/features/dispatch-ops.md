# Feature: Dispatch Templates, Recurring & Bulk Import

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Dispatchers need job templates, recurring materialization, CSV bulk import, a failure-reason catalog, and static capacity/eligibility checks on assign — without new Kafka event types or ETA worker changes.

## Scope

### In scope

- Job templates (customer, priority, notes, stop blueprint, optional capacity/licence requirements)
- Recurring schedules → materialize via existing `CreateJob` (API ticker)
- CSV job import → `CreateJob` per row
- Failure-reason catalog; optional code on fail transition
- Static capacity / licence eligibility fields evaluated synchronously on assign (extend dispatch-gates)
- Vehicle `payloadCapacityKg`; job `requiredPayloadKg` / `requiredLicenseClass`
- Entitlement `dispatch_ops` (Professional+)
- ostoul-web: Dispatch templates / import UI

### Out of scope

- New event types (reuse `job.created` / `job.assigned` / `job.status_changed` via CreateJob/Assign/SetStatus only)
- ETA worker logic changes
- Multi-vehicle VRP (single-job optimize lives under `dispatch` / OSRM R5, not this entitlement)

## Dependencies

- Domains: dispatch, catalog vehicles/drivers
- Feature docs: dispatch-jobs, dispatch-gates

## API changes

- `/api/v1/dispatch/templates` CRUD + `POST .../{id}/materialize`
- `/api/v1/dispatch/schedules` CRUD (recurring)
- `/api/v1/dispatch/failure-reasons` CRUD
- `/api/v1/dispatch/jobs/import` CSV
- Extend job create/assign gates; `GET /ops/can-assign` optional `jobId`
- Auth: Admin/Dispatcher write; entitlement on ops endpoints

## Database changes

- `job_templates`, `job_recurring_schedules`, `job_failure_reasons`
- `jobs`: `template_id`, `required_payload_kg`, `required_license_class`, `failure_reason_code`
- `vehicles`: `payload_capacity_kg`
- Migration `000054_dispatch_ops.sql`

## Event changes

- None new. Template/import/recurring paths call existing `CreateJob` so existing `job.*` publishes apply.

## UI changes

- ostoul-web Dispatch → jobs, templates (full-page multi-stop editor), schedules, failure reasons, job import, **dispatch settings**
- Trips live under Fleet (GPS journeys), not Dispatch

## Edge cases

- Cross-tenant → 404
- Assign: capacity insufficient / licence ineligible → 409 block
- Fail status with unknown reason code → 400 when catalog non-empty and code provided
- Recurring ticker skips inactive schedules; no-op without Dispatch service

## Rollout plan

- Entitlement `dispatch_ops`; goose migration; start recurring ticker in API process

## Open questions

- None for MVP
