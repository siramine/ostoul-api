# Feature: School / passenger transport

| Field | Value |
|-------|-------|
| **Status** | approved — **S1–S5 shipped**; **S6 map-based routes/stops done** (D11); **OSRM R4** parent live / arrival road ETA + route corridor |
| **Owner** | platform |
| **Created** | 2026-08-11 |
| **Updated** | 2026-08-14 |
| **Related ADRs** | ADR-0001, ADR-0003, ADR-0004, ADR-0005 |
| **Parent plan** | [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) |
| **Mobile contract** | [school-mobile-apps.md](school-mobile-apps.md) |

**Locked defaults (parent plan):** D1 email magic-link first; D2 JSON body refresh; D3 `position_source` default `hybrid`; D4 boarding = driver-app confirm only; D6 defer SMS web share links; D7 SOS = driver-app only; D9 parent live = poll first; **D11 map-first routes/stops** (no lat/lng typing).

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
| **S5** | Calendar exceptions, reports, admin polish, per-vehicle position-source |
| **S6** | Map-based routes/stops admin (D11) — **done** |

External Driver app starts after **S2+S2b** on staging; Parent after **S3**; phone-only pilots after **S3b**. Do **not** start S4 until S3b review is signed off.

## S1 shipped (registry)

| Surface | Status |
|---------|--------|
| `internal/school` + `/api/v1/school/…` students, guardians/links, routes/stops, passengers, assignments, settings | done |
| Entitlement `school_transport` (Pro+) + audit on mutations | done |
| ostoul-web School nav: Students, Guardians, Routes, Assignments | done (same wave) |
| Seed `org_atlas` linked demo (students ↔ guardians ↔ route/stops ↔ assignment) | done |
| OpenAPI tag `School` + [api/implemented.md](../api/implemented.md) | done |

## S2 shipped (run day + driver attendance/SOS)

| Surface | Status |
|---------|--------|
| `school_runs` / `school_run_stops` / `school_attendance` + materialize | done |
| Admin `POST /runs/materialize`, `GET/PATCH /runs` | done |
| Driver `/api/v1/school/driver/*` me, runs/today, board, start/complete, arrive/depart, attendance, SOS | done |
| Events `school.run_*`, `stop_*`, `student_boarded/alighted`, `school.sos` + alert `school_sos` | done |
| ostoul-web **Today’s runs** monitor (list/detail + materialize + status actions) + en/fr/ar | done (same wave) |
| Seed Casa demo: `seed_srn_1` in-progress morning + `seed_srn_2` afternoon + yesterday `seed_srn_y1` | done |
| Phone GPS positions / push tokens / refresh | **not** in S2 (S2b / S3b) |

## S2b shipped (mobile auth + push)

| Surface | Status |
|---------|--------|
| `POST /auth/refresh` + `auth_refresh_tokens` (D2 JSON body; user + guardian) | done |
| Parent magic-link request/verify + admin `POST /guardians/{id}/invite` (D1 email) | done |
| `mobile_push_tokens` register/unregister for `ostoul_driver` + `school_parent` (+ org apps via `/auth/me/push-tokens`) | done (FCM/APNs send when env set; no-op OK) |
| OpenAPI tags `SchoolDriver` / `SchoolParent` | done |
| ostoul-web **App invites** + guardian Invite action + en/fr/ar | done (same wave) |
| Seed `org_atlas` guardian `seed_sgu_1` with `last_invited_at` | done |
| Parent live / phone GPS positions | **not** in S2b (S3 / S3b) |

## S3 shipped (parent live + attendance)

| Surface | Status |
|---------|--------|
| Parent JWT `GET /me`, `/students`, `/students/{id}/today`, `/live`, `/attendance`, `PATCH /me/preferences` | done |
| Live snaps `vehicle_current_state` via tenant `precisionM` (poll primary — D9); SSE deferred | done |
| Privacy: linked students only; 404 unlinked; no sibling ids/names in live/today | done (trust test) |
| Admin `GET /school/runs/{id}/board` for ops attendance visibility | done |
| ostoul-web Today’s runs detail shows attendance board + en/fr/ar | done (same wave) |
| Seed `seed_sat_1` attendance for Amina / parent history | done |
| Phone GPS positions / SSE live stream | **not** in S3 (S3b / S3 follow-up) |

## S3b shipped (phone GPS ingest)

| Surface | Status |
|---------|--------|
| Driver `POST /school/driver/runs/{id}/positions` → `ingestion.Pipeline` | done |
| Virtual `devices.kind=mobile_driver`, IMEI `MOBILE-{vehicleId}` (no Traccar) | done |
| Honor `position_source`: tracker 409 / phone allow / hybrid prefer fresher tracker (30s, D3) | done |
| `idempotencyKey` → stable `Position.ID`; attrs `source=mobile_driver` | done |
| VCS dual-write via existing ingest `AfterPositionsTx` | done |
| ostoul-web **Transport settings** + Today’s runs source badge + en/fr/ar | done (same wave) |
| Seed `seed_dev_mobile_1` (`MOBILE-seed_veh_1`) for `org_atlas` | done |
| SSE live stream / S4 deviation workers | **not** in S3b |

## S4 shipped (safety workers)

| Surface | Status |
|---------|--------|
| Workers `school-boarding` / `school-deviation` / `school-arrival` + `processed_events` idempotency | done |
| Events `school.missed_pickup`, `school.arrival_imminent`, `school.route_deviated` (+ reuse `school.sos`) | done |
| Alerts `school_missed_pickup`, `school_route_deviation` (+ existing `school_sos`) | done |
| Settings: `corridorRadiusM`, `arrivalImminentM`, `notifyParentOnDeviation` | done |
| Push hooks (no-op sender OK) for missed / arrival / deviation | done |
| Privacy: medical omitted from parent + driver unless policy; parent payload isolation | done (trust tests) |
| ostoul-web **Safety** board + Transport settings safety fields + en/fr/ar | done (same wave) |
| SSE / calendar / reports | **not** in S4 (S5) |

## S5 shipped (calendar + reports + admin polish)

| Surface | Status |
|---------|--------|
| `school_calendar_exceptions` CRUD (`no_service` / `alt_route`) | done |
| Materialize skips holidays; applies alt-route substitution | done |
| `GET /school/reports/attendance` + `GET /school/reports/on-time` (+ CSV) | done |
| Invite returns `inviteUrl` + `deepLink` (`ostoul-parent://…`) | done |
| Per-vehicle `vehicles.school_position_source` override (tenant default hybrid — D3) | done |
| ostoul-web **Calendar**, **Attendance report**, **On-time report** + invite/vehicle polish + en/fr/ar | done (same wave) |
| Seed calendar `seed_sce_1..3`, phone override on `seed_veh_1`, attendance/alerts/push | done |
| Parent SSE / SMS OTP / `school_share_links` | Parent SSE + `school_share_links` **done**; SMS OTP still deferred |

## S6 shipped (map-based routes/stops)

| Surface | Status |
|---------|--------|
| ostoul-web `SchoolRoutesView` (map-first, Sites/Geofences pattern) | done |
| Click-to-place stop → name/window/radius form (no lat/lng fields) | done |
| Relocate / edit / reorder / passengers / delete stop | done |
| API `GET/PATCH/DELETE /school/stops/{id}` (+ OpenAPI / implemented.md) | done |
| en / fr / ar `schoolRoutes.*` | done |

## OSRM R4 (road ETA + corridor)

| Surface | Status |
|---------|--------|
| Parent live `distanceM` / `etaAt` via OSRM when `OSTOUL_OSRM_URL` set (`etaSource` osrm\|haversine) | done |
| `school.arrival_imminent` uses same road distance/duration (threshold + ETA); haversine fallback | done |
| `GET /school/routes/{id}/route` ordered-stop corridor geometry (compute-on-read; empty when OSRM off) | done |
| Entitlement `school_transport` unchanged | done |
| Free-flow honesty (no live-traffic claims) | done |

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
| POST | `/guardians/{id}/invite` | Email deep link for Parent app; S5 returns `inviteUrl` + `deepLink` |
| GET/POST | `/students/{id}/share-links` | Parent-without-app live share links |
| POST | `/share-links/{id}/revoke` | Revoke share link |
| GET | `/api/v1/public/school/share/{token}` | Public privacy-safe live (unauthenticated) |
| GET/POST | `/routes` | Named routes |
| GET/PATCH | `/routes/{id}` | |
| GET | `/routes/{id}/route` | OSRM free-flow corridor from ordered stops (empty geometry when routing off) |
| GET/POST | `/routes/{id}/stops` | Ordered stops |
| PUT | `/routes/{id}/stops/reorder` | |
| GET/PATCH/DELETE | `/stops/{id}` | Map coords + metadata; delete rejects run/attendance refs |
| PUT | `/stops/{id}/passengers` | Expected students |
| GET/POST | `/assignments` | vehicle + driver + route + dates |
| POST | `/import/{entity}` | CSV import |
| POST | `/runs/materialize` | Instantiate run day |
| GET | `/runs?date=` | List runs |
| GET/PATCH | `/runs/{id}` | Ops monitor |
| GET/PATCH | `/settings` | `position_source`, privacy defaults |
| GET/POST | `/calendar-exceptions` | Holidays / alt routes (S5) |
| GET/PATCH/DELETE | `/calendar-exceptions/{id}` | |
| GET | `/reports/attendance` | S5 |
| GET | `/reports/on-time` | S5 |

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
| `vehicles` (extend) | `school_position_source` optional override (S5) |

## Event changes

**Produced in S2–S4** (see [events.md](../events.md)):

| Type | When | Consumers | Wave |
|------|------|-----------|------|
| `school.run_started` | start run | push to ops; driver confirm | **S2** |
| `school.run_completed` | complete | reports | **S2** |
| `school.stop_arrived` | geofence or driver arrive | attendance assist | **S2** (driver confirm) |
| `school.stop_departed` | geofence or driver depart | missed-pickup check | **S2** (driver confirm) |
| `school.student_boarded` | attendance board | parent push (opt-in) | **S2** |
| `school.student_alighted` | attendance alight | parent push | **S2** |
| `school.missed_pickup` | depart w/ expected not boarded | parent + driver + ops | **S4** |
| `school.arrival_imminent` | ETA / distance worker | parent push | **S4** |
| `school.route_deviated` | corridor / skip-stop | alerts, ops, policy parent | **S4** |
| `school.sos` | driver SOS | alerts, high-sev push | **S2** (alert `school_sos`) |

**Reuse (no new type):** `position.received` from Pipeline for phone GPS — set `Attributes.source=mobile_driver` (Producer stays `"ingestion"`).

**Workers:** `school-boarding`, `school-deviation`, `school-arrival`, notifications + push.

**Alert types (new):** `school_route_deviation`, `school_sos`, `school_missed_pickup`, `school_run_late` (optional).

## Phone GPS vs hardware (**S3b shipped**)

Phone GPS is a **second adapter** into `ingestion.Pipeline` — do **not** change the Traccar position engine. Rules locked in parent plan §5.7 and [school-mobile-apps.md](school-mobile-apps.md). Hybrid prefer-fresher window: **30 seconds**.

| Policy | Behavior |
|--------|----------|
| `tracker` | Reject driver position POSTs (**409**) |
| `phone` | Allow; auto virtual `devices.kind=mobile_driver` |
| `hybrid` (default D3) | Both; prefer fresher tracker within 30s |

## UI changes

ostoul-web **School** (admin only): Students, Guardians, App invites, **Routes (map)**, Assignments, Today’s runs, **Calendar**, **Attendance / On-time reports**, **Safety**, **Transport settings** (tenant position source + corridor/arrival; per-vehicle override on Edit vehicle).

### S6 — Map-based routes & stops (**done**, D11)

**Shipped:** Dedicated Routes map view (`SchoolRoutesView`) — select route → numbered stop pins on `LocationMap`; click map to place stop → name/window/radius form (coords from pin, no lat/lng fields); relocate / edit / passengers / reorder / delete; API `GET/PATCH/DELETE /school/stops/{id}`.

No full driver/parent PWA requirement. Billing label en/fr/ar for `school_transport`.

## Edge cases

- Cross-tenant 404; parent JWT scoped to linked students only
- Parent live/today JSON must never contain other student ids/names (contract test)
- Medical notes omitted from driver/parent unless policy allows
- Phone positions rejected when `position_source=tracker`
- Plan without `school_transport` → 403 (including guardian JWT on that tenant)
- Soft-delete / GDPR erase hooks for student/guardian PII — **done** (`student:{id}` / `guardian:{id}` export + erase)

## Rollout plan

1. F0: this doc + mobile doc approved + entitlement + planned events.
2. S1 registry → S2 driver APIs → S2b auth/push → S3 parent → S3b phone → S4 safety → S5 polish.
3. External apps against staging per wave gates above.

## Open questions

Resolved via D1–D10. Remaining (ops): deep-link domain ownership; when to add SMS OTP; real FCM/APNs credentials.
