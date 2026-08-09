# Feature: Support Tickets & SLA

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Replace Help→roadmap with real support: tickets linked to vehicle/device, severity, SLA due-at, assignee, notes, resolve/close — without Kafka notification workers.

## Scope

### In scope

- Ticket CRUD + status machine
- Internal notes
- SLA due defaults from severity (unless client provides `slaDueAt`)
- Optional SMTP email on create/resolve when configured (same mailer as reports)
- Entitlement `support` (Professional+)
- Viewer read-only via `withAuth` / `withWrite`

### Out of scope

- Kafka notification worker types
- Reliability write-side; deep-link fields only
- Live chat / customer portal

## Dependencies

- Domains: vehicles, devices (optional FKs)
- External: SMTP via existing notifications email sender

## API changes

- `GET/POST /api/v1/support/tickets`
- `GET/PATCH /api/v1/support/tickets/{id}`
- `GET/POST /api/v1/support/tickets/{id}/notes`
- `POST /api/v1/support/tickets/{id}/resolve|close`

## Database changes

- `support_tickets`, `support_ticket_notes` — migration `000047_support_tickets.sql`

## Event changes

- None

## UI changes

- ostoul-web Operations → Support list + manage FormSpec (notes / resolve / close)

## Edge cases

- Cross-tenant ticket → 404
- SLA defaults: critical 4h, high 8h, medium 24h, low 72h

## Rollout plan

- Entitlement `support`; goose migration

## Open questions

- None for MVP
