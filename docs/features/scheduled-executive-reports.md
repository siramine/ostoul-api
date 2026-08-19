# Feature: Scheduled executive reports

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | engineering |
| **Created** | 2026-08-04 |
| **Updated** | 2026-08-04 |
| **Ticket** | P1–P5 |

## Goal / problem statement

Email fleet operators a recurring executive operations summary (daily or weekly) in EN/FR, with per-recipient language and PDF prefs, gated on Professional+.

## Scope

### In scope

- Tables `report_schedules` + `report_runs` (migration `000036`)
- In-process scheduler ticker claiming due `next_run_at`
- HTML executive assembler EN/FR; email via SMTP
- Cadence `daily` | `weekly` (timezone-aware `next_run_at`, period window 24h / 7d)
- Per-recipient prefs on `recipients` JSONB: `{ email, locale?, includePdf? }`
- Legacy string emails in JSONB still accepted
- Entitlement `scheduled_reports` (Professional / Enterprise)
- Web `ReportsView` under Administration: create, preview, run, history

### Out of scope

- PDF artifact generation/attachment (prefs stored; send remains HTML)
- PATCH update schedule
- Restricting recipients to org users only

## Dependencies

- Domains: analytics distance, fuel logs, jobs/stops, alerts, work orders, billing entitlements, SMTP
- Feature docs: i18n email locale helpers

## API changes

| Method | Path | Notes |
|--------|------|-------|
| GET/POST | `/api/v1/report-schedules` | Admin; entitlement `scheduled_reports` |
| POST | `/api/v1/report-schedules/preview` | `{ locale, cadence?, template?, from?, to? }` — optional period override; else cadence window (daily → 24h) |
| DELETE | `/api/v1/report-schedules/{id}` | |
| POST | `/api/v1/report-schedules/{id}/run` | Force run |
| GET | `/api/v1/report-runs` | |
| GET | `/api/v1/report-runs/{id}/html` | |

### Recipient DTO

```json
{ "email": "ops@example.com", "locale": "fr", "includePdf": true }
```

- `locale`: `en` \| `fr`; omit to inherit schedule `locale`
- `includePdf`: defaults from schedule `includePdf` when omitted/false on create normalize
- Create also accepts legacy `["ops@example.com"]`

## Database changes

- `report_schedules.recipients` JSONB — object array (no new migration for P5)

## UI changes

- `ReportsView`: schedules list shows cadence + recipient email with locale/pdf markers
- Create form: one email per line; optional `|fr` / `|en` / `|pdf` suffixes

## Edge cases

- Empty / whitespace emails dropped; create fails if none remain
- Bad recipient locale cleared → schedule default at send time
- Starter plan → 403 `plan_required` and plan-required empty state on web
- Execute renders once per distinct effective locale among recipients
- **SMTP unset (`Mailer == nil`) or zero successful sends:** run is marked `failed` with `smtp_not_configured` / `no_recipients_sent` — never `ready`
- **Due scheduler:** claims rows with `FOR UPDATE SKIP LOCKED` and a short `next_run_at` lease so overlapping API instances do not double-send; failed runs release the claim for retry

## Acceptance criteria

1. Daily schedule advances `next_run_at` by ~1 day at `hourLocal` in schedule timezone
2. Weekly schedule lands on configured `dayOfWeek`
3. Run/send uses per-recipient locale when set
4. Professional can create schedule with recipient objects; starter gets 403
5. Preview with `cadence:daily` uses 24h snapshot window
6. Run without SMTP fails closed (status `failed`, not silent `ready`)