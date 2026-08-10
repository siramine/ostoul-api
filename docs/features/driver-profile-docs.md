# Feature: Driver Profile Documents & Expiry Reminders

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Fleet operators need driver compliance packaging (licence category/expiry, employment fields, documents, training, manual incidents) and nightly expiry reminder emails — without a scoring engine or Kafka notification workers.

## Scope

### In scope

- Driver profile fields: licence category/expiry (existing), employee ID, employment status, email; branch already exists (O4)
- Document attachments with optional expiry dates
- Training records CRUD
- Manual incident registry (not event-derived)
- Reminder settings + API-process ticker (SMTP), same pattern as maintenance depth / scheduled reports
- Entitlement `driver_compliance` (Professional+)
- ostoul-web: deepen Drivers forms/screens

### Out of scope

- Driver safety scoring engine / coaching-from-alerts / dispute-of-event-scores
- Kafka notification workers or new event types
- Offline driver sync / push

## Dependencies

- Domains: catalog drivers, platform/storage, notifications SMTP
- Feature docs: fleet-vehicle-crud, branches-depots, maintenance-depth, scheduled-executive-reports

## API changes

- Extend `POST/PATCH /api/v1/drivers` with `employeeId`, `employmentStatus`, `email`
- `/api/v1/drivers/{id}/documents` (+ download)
- `/api/v1/drivers/{id}/training`
- `/api/v1/drivers/{id}/incidents`
- `/api/v1/drivers/reminder-settings` GET/PATCH
- Auth: Admin/Dispatcher write; Viewer read; entitlement on depth endpoints

## Database changes

- `drivers`: `employee_id`, `employment_status`, `email`
- `driver_documents`, `driver_training`, `driver_incidents`
- `driver_reminder_settings`
- Migration `000053_driver_profile_docs.sql`

## Event changes

- None

## UI changes

- ostoul-web People → deepen Drivers (profile fields, documents, training, incidents) + reminder settings FormSpec/nav

## Edge cases

- Cross-tenant document/training/incident IDs → 404
- Reject depth endpoints without `driver_compliance`
- Reminder ticker skips when SMTP unset or settings inactive / empty recipients
- Licence expiry reminders also cover document expiry when set

## Rollout plan

- Entitlement `driver_compliance`; goose migration; start reminder ticker in API process beside maintenance

## Open questions

- None for MVP
