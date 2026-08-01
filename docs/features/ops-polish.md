# Feature: Ops Polish

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Iteration** | I10 |

## Goal / problem statement

Close web holes where the API already exists: shareable job URLs, exception→alert deep links, webhook delivery inspection, DVIR template picker, persisted alert notes, assign preflight, and small admin copy fixes.

## Scope

### In scope

- `/jobs/:id` History routing + job detail loading state
- Exceptions board opens alert drawer via `?alert=`
- Webhook manage flow shows recent deliveries (`GET /webhooks/{id}/deliveries`)
- DVIR form selects from `GET /dvir/templates`
- Alert rule delete (+ edit via existing PATCH)
- Persist alert notes (`alerts.notes` + `PATCH /alerts/{id}/notes`)
- `canAssign` preflight before assign
- Map fit toast; SSO SCIM URL honesty; geofence/compliance toast cleanup

### Out of scope

- Outbound email/SMS (I11) — done; see [notify-out](notify-out.md)
- OTA ack lifecycle (I12) — done; see [ota-real](ota-real.md)
- SCIM protocol (I13)

## Dependencies

- Domains: alerts, dispatch, webhooks, catalog SSO
- External: Postgres

## API changes

- `PATCH /api/v1/alerts/{id}/notes` — body `{ "notes": "..." }`; returns Alert
- Alert schema gains optional `notes`

## Database changes

- `migrations/000024_alert_notes.sql` — `alerts.notes TEXT NOT NULL DEFAULT ''`

## UI changes

- Routing, AlertsView rules actions, JobDetail loading, webhook form deliveries, DVIR select, assign preflight

## Edge cases

- Empty notes clears to `''`
- Job deep link with unknown id shows load error toast
- `canAssign` blockers shown before mutate (same shape as 409 assign)

## Rollout plan

- Apply migration 24; ship web + API together
