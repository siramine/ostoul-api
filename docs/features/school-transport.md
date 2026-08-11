# Feature: School / passenger transport

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-11 |
| **Updated** | 2026-08-11 |
| **Related ADRs** | ADR-0001, ADR-0003, ADR-0004, ADR-0005 |
| **Parent plan** | [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) |
| **Mobile contract** | [school-mobile-apps.md](school-mobile-apps.md) |

**Locked defaults (parent plan):** D1 email magic-link first; D2 JSON body refresh; D3 `position_source` default `hybrid`; D4 boarding = driver-app confirm only; D6 defer SMS web share links; D7 SOS = driver-app only; D9 parent live = poll first.

## Goal / problem statement

Schools and passenger transport operators need routes/stops, students/guardians, run-day boarding, attendance, arrival notices, deviation / SOS, and privacy controls — plus **backend contracts** for native Driver and Parent apps (apps live in separate repos).

## Scope

### In scope (ostoul-api / ostoul-web admin)

- Package `internal/school`; HTTP under `/api/v1/school/…`
- Entitlement `school_transport` (Professional+)
- Registry: students, guardians, links, routes, stops, assignments, calendar exceptions, CSV import
- Run day: materialize runs, attendance, driver board/arrive/depart/SOS APIs
- Tenant settings: `position_source` (`tracker` \| `phone` \| `hybrid`), precision, medical-share, auto-board (default off — D4)
- Parent live + attendance history APIs (poll MVP — D9)
- Phone GPS ingest as **second Pipeline adapter** (not a Traccar engine change) — see mobile doc § Phone GPS
- Push token store + push channel (no-op stub OK in dev)
- Privacy: guardian scope, snapped location, medical notes Admin-only by default
- Admin UI nav group **School** (ops/admin only — not driver/parent product UX)
- Audit on mutating Admin/Dispatcher actions; PII access audit

### Out of scope

- Native iOS/Android UI (external repos)
- Auto-board on geofence (D4 — driver confirm only)
- SMS OTP as primary guardian auth (D1 — magic-link first; SMS later)
- Parent SSE as v1 primary (D9 — poll first; SSE follow-up)
- Job `tracking_links` reuse for parents (D6 — defer; new `school_share_links` if needed later)
- Overloading dispatch `jobs` for bus runs
- Route *optimization* solvers
- Dual-write SOS into Traccar alarms (D7)

## Waves (implementation order)

| Wave | Scope |
|------|--------|
| **S1** | Registry + tenant settings |
| **S2** | Run day + driver attendance/SOS APIs |
| **S2b** | Refresh tokens, guardian magic-link, push token store |
| **S3** | Parent live (poll) + attendance history |
| **S3b** | Phone GPS → `ingestion.Pipeline` + virtual devices |
| **S4** | Deviation, arrival_imminent, missed pickup, privacy tests |
| **S5** | Calendar exceptions, reports, admin polish, position-source UI |

Do **not** start S1 domain code until F0 is done. External Driver app starts after **S2+S2b** on staging; Parent after **S3**; phone-only pilots need **S3b**.

## Entitlement choice

**`school_transport` (Professional+)**.

| Option | Why not / why |
|--------|----------------|
| Reuse `dispatch` | School runs are not dispatch jobs; separate package and privacy model |
| Enterprise-only | Competitive sellable claim is Professional+ |
| **`school_transport`** | Matches plan §3.1; gates admin + driver + parent surfaces |

Guardian JWTs still require the tenant plan to include `school_transport` (Billing.Require by `tenantId` from token).

## Dependencies

- Domains: vehicles, drivers, devices (extend `kind`), geofences (optional stop link), billing, notifications, `ingestion.Pipeline`, trackinglinks precision helpers (`SnapCoordinate` only)
- Feature docs: [school-mobile-apps.md](school-mobile-apps.md) (canonical mobile contract), parent O12 plan
- Platform gaps (before S2b/S3 app integration): refresh tokens, guardian magic-link, push provider

## API changes

### Admin / registry (`/api/v1/school`)

| Method | Path | Purpose |
|--------|------|---------|
| GET/POST | `/students` | Identity, grade, medical (restricted), status |
| GET/PATCH | `/students/{id}` | |
| GET/POST | `/guardians` | Contacts, notification prefs |
| GET/PATCH | `/guardians/{id}` | |
| POST | `/students/{id}/guardians` | Link relationship |
| POST | `/guardians/{id}/invite` | Email deep link for Parent app |
| GET/POST | `/routes` | Named routes |
| GET/PATCH | `/routes/{id}` | |
| GET/POST | `/routes/{id}/stops` | Ordered stops |
| PUT | `/routes/{id}/stops/reorder` | |
| PUT | `/stops/{id}/passengers` | Expected students |
| GET/POST | `/assignments` | vehicle + driver + route + dates |
| POST | `/import/{entity}` | CSV import |
| POST | `/runs/materialize` | Instantiate run day |
| GET | `/runs?date=` | List runs |
| GET/PATCH | `/runs/{id}` | Ops monitor |
| GET/PATCH | `/settings` | `position_source`, privacy defaults |
| GET | `/reports/attendance` | |
| GET | `/reports/on-time` | |

### Driver / Parent mobile

Full contract: [school-mobile-apps.md](school-mobile-apps.md). Summaries:

- Driver: `/api/v1/school/driver/*` — runs today, board, start/complete, arrive/depart, attendance, SOS, positions, push-tokens
- Parent: `/api/v1/school/parent/*` — magic-link auth, me, students, today, live (poll), attendance, preferences, push-tokens
- Shared platform: `POST /api/v1/auth/refresh` (JSON body — D2)

## Database changes

| Table | Purpose |
|-------|---------|
| `school_students` | Identity, class/grade, medical notes, status |
| `school_guardians` | Contacts, prefs |
| `school_guardian_links` | student ↔ guardian |
| `school_guardian_auth_challenges` | Magic-link / OTP challenges |
| `school_guardian_sessions` / refresh | Or extend `auth_tokens` with purpose |
| `school_routes` / `school_stops` | Routes + ordered stops |
| `school_stop_passengers` | Expected riders |
| `school_route_assignments` | vehicle + driver + route |
| `school_calendar_exceptions` | Holidays / alt routes |
| `school_runs` | `scheduled` → `in_progress` → `completed` |
| `school_attendance` | boarded / alighted / absent / no_show + source |
| `school_tenant_settings` | `position_source` (default `hybrid` — D3), precision, medical-share, auto-board |
| `school_privacy_policies` | Retention, guardian scopes |
| `mobile_push_tokens` | FCM/APNs for school apps |
| `devices` (extend) | `kind=mobile_driver` virtual device; IMEI `MOBILE-{vehicleId}` |

## Event changes

**Planned** (document in [events.md](../events.md); constants with first producer PR):

| Type | When | Consumers |
|------|------|-----------|
| `school.run_started` | start run | push to ops; driver confirm |
| `school.run_completed` | complete | reports |
| `school.stop_arrived` | geofence or driver arrive | attendance assist |
| `school.stop_departed` | geofence or driver depart | missed-pickup check |
| `school.student_boarded` | attendance board | parent push (opt-in) |
| `school.student_alighted` | attendance alight | parent push |
| `school.missed_pickup` | depart w/ expected not boarded | parent + driver + ops |
| `school.arrival_imminent` | ETA / distance worker | parent push |
| `school.route_deviated` | corridor / skip-stop | alerts, ops, policy parent |
| `school.sos` | driver SOS | alerts, high-sev push |

**Reuse (no new type):** `position.received` from Pipeline for phone GPS — set `Attributes.source=mobile_driver` (Producer stays `"ingestion"`).

**Workers:** `school-boarding`, `school-deviation`, `school-arrival`, notifications + push.

**Alert types (new):** `school_route_deviation`, `school_sos`, `school_missed_pickup`, `school_run_late` (optional).

## Phone GPS vs hardware (document only in F0)

Phone GPS is a **second adapter** into `ingestion.Pipeline` — do **not** change the Traccar position engine. Rules locked in parent plan §5.7 and [school-mobile-apps.md](school-mobile-apps.md).

| Policy | Behavior |
|--------|----------|
| `tracker` | Reject driver position POSTs |
| `phone` | Allow; auto virtual `devices.kind=mobile_driver` |
| `hybrid` (default D3) | Both; prefer fresher tracker within N seconds |

## UI changes

ostoul-web **School** (admin only): Students, Guardians, Routes, Assignments, Today’s runs, Settings (position source), Privacy, Reports, App invites.

No full driver/parent PWA requirement. Billing label en/fr/ar for `school_transport`.

## Edge cases

- Cross-tenant 404; parent JWT scoped to linked students only
- Parent live/today JSON must never contain other student ids/names (contract test)
- Medical notes omitted from driver/parent unless policy allows
- Phone positions rejected when `position_source=tracker`
- Plan without `school_transport` → 403 (including guardian JWT on that tenant)
- Soft-delete / GDPR erase hooks for student/guardian PII

## Rollout plan

1. F0: this doc + mobile doc approved + entitlement + planned events.
2. S1 registry → S2 driver APIs → S2b auth/push → S3 parent → S3b phone → S4 safety → S5 polish.
3. External apps against staging per wave gates above.

## Open questions

Resolved via D1–D10. Remaining (ops): deep-link domain ownership; when to add SMS OTP / parent SSE / `school_share_links`.
