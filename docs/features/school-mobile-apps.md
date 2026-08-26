# Feature: School mobile apps (API & platform prep)

| Field | Value |
|-------|-------|
| **Status** | approved — **S2–S5 shipped** (driver/parent APIs, phone GPS, safety push, invite deep-link + per-vehicle position override) |
| **Owner** | platform |
| **Created** | 2026-08-11 |
| **Updated** | 2026-08-12 |
| **Related ADRs** | ADR-0001, ADR-0002, ADR-0003, ADR-0004, ADR-0005 |
| **Parent plan** | [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) |

**Verified 2026-08-12:** Pipeline can accept non-Traccar positions; refresh + guardian magic-link + push token store shipped in **S2b**; parent live/today/attendance/prefs shipped in **S3** (poll — D9); phone GPS ingest shipped in **S3b**; safety workers + push hooks shipped in **S4**; calendar/reports + invite deep-link + per-vehicle `schoolPositionSource` shipped in **S5**. Locked defaults: D1–D10 in parent plan.

## Goal / problem statement

School transport needs two **native mobile apps** (separate repos, not ostoul-web):

1. **Driver app** — today’s route, ordered pickup stops, passenger list, confirm board/alight, SOS; optionally **publish phone GPS** when the school does not use hardware trackers.
2. **Parent app** — live bus location relative to the child’s stop/home, ETA / distance, attendance history, notification preferences.

Ostoul owns identity, tenancy, routes, runs, attendance, telemetry pipeline, and push fan-out. Mobile apps are thin clients over versioned APIs.

## Scope

### In scope (ostoul-api / ostoul-web admin)

- Driver-scoped school APIs (`/api/v1/school/driver/…`)
- Parent/guardian-scoped school APIs (`/api/v1/school/parent/…`)
- Guardian authentication (email magic-link → JWT; SMS OTP later)
- Mobile refresh-token (JSON body access + refresh) for both apps
- Phone GPS position ingest into `ingestion.Pipeline` (same trips/geofences/alerts path as Traccar)
- Tenant policy: position source = `tracker` \| `phone` \| `hybrid`
- Push token registration + notification channel `push` (FCM/APNs; no-op stub OK in dev)
- OpenAPI contract + golden fixtures for external app teams
- Admin UI: enable phone tracking, invite guardians, deep-link / QR for app onboarding

### Out of scope (other projects)

- iOS/Android UI, offline map SDKs, store listings
- Native background location tuning (apps own OS permissions; API documents rate limits)
- In-app chat / payments

## App responsibilities vs Ostoul

| Concern | Driver app | Parent app | Ostoul |
|---------|------------|------------|--------|
| Login / session | UI | UI | Auth APIs, JWT/refresh |
| Route map & stops | Render | — | Run + stop geo payload |
| Confirm pickup | UI + call | — | Attendance write + events |
| Phone GPS | Collect + POST | — | Normalize → Pipeline |
| Live bus map | — | Render | Parent live location API / SSE |
| Attendance history | Today’s board | History | Query APIs |
| Push UX | Local handle | Local handle | Token store + send |
| Admin config | — | — | ostoul-web School screens |

---

## Architecture

```mermaid
flowchart LR
  subgraph Apps["External mobile repos"]
    DA[Driver app]
    PA[Parent app]
  end

  subgraph Ostoul["ostoul-api"]
    DAH["/school/driver/*"]
    PAH["/school/parent/*"]
    AUTH[auth + guardian OTP]
    POS["POST …/positions → Pipeline"]
    PIPE[ingestion.Pipeline]
    OB[event_outbox]
    PUSH[push fan-out]
  end

  TR[Traccar / hardware]
  KF[Kafka workers]
  PG[(Postgres)]

  DA --> AUTH
  DA --> DAH
  DA --> POS
  PA --> AUTH
  PA --> PAH
  TR --> PIPE
  POS --> PIPE
  PIPE --> PG
  PIPE --> OB
  OB --> KF
  KF --> PUSH
  PUSH --> DA
  PUSH --> PA
```

**Position sources (ADR-0001):** Traccar remains the hardware path. Phone GPS is a **second adapter** into the same Pipeline — not a bypass of trips/geofences/alerts.

---

## Auth

### Driver

- Org user with role **Driver** linked via `users.driver_id` → `drivers.id` (existing JWT `driver_id` claim).
- School driver routes require `PermDriverWrite` + entitlement `school_transport` (no separate school-perm catalog for MVP).
- `POST /auth/login` → access JWT + **refresh**; `POST /auth/refresh` with JSON `{ refreshToken }` (D2).
- Optional later: `POST /auth/devices/register` for install revoke — not required for MVP.
- Scope: driver only sees runs where assignment `driver_id` matches JWT `driver_id`.

### Parent / guardian

- Guardians are **not** fleet org operators. Auth surface (**S2b shipped**):
  - MVP (D1): `POST /api/v1/school/parent/auth/magic-link/request` + `…/verify` (email)
  - Admin: `POST /api/v1/school/guardians/{id}/invite` (stamps `lastInvitedAt`, emails magic-link when SMTP set; **S5** returns `inviteUrl` + `deepLink`)
  - Follow-up: OTP SMS when ready
- Guardian JWT: `aud=school_parent`, claims `guardianId` / `sub`, `tenantId`; role `SchoolParent` (no org RBAC).
- **Entitlement:** validate tenant plan has `school_transport` using `tenantId` from token.
- Invite: Admin creates guardian + links; email deep link for Parent app (`/auth/parent-magic?token=…`).

### Tokens (**S2b shipped**)

| Token | Audience | TTL (suggested) | Status |
|-------|----------|-----------------|--------|
| Driver / org access | `ostoul` | `OSTOUL_JWT_TTL` (15–60 min prod default 1h) | done |
| Driver / org refresh | store + rotate | `OSTOUL_JWT_REFRESH_TTL` (default 30d) | done |
| Parent access | `school_parent` | same access TTL | done |
| Parent refresh | store + rotate | same refresh TTL | done |

`POST /api/v1/auth/refresh` accepts `{ "refreshToken" }` and returns a new access + rotated refresh for both user and guardian subjects.

---

## Driver app — API contract

Base: `/api/v1/school/driver` — JWT Driver + entitlement `school_transport`.

**S2 shipped** (OpenAPI tag `SchoolDriver`): me, runs/today, run get, board, start/complete, arrive/depart, attendance (+ batch), SOS.  
**S2b shipped:** push-tokens register/unregister; shared `POST /auth/refresh`.  
**S3b shipped:** `POST …/positions` → Pipeline + virtual `mobile_driver` devices.

| Method | Path | Purpose | Status |
|--------|------|---------|--------|
| GET | `/me` | Profile, assigned vehicle, phone-tracking eligibility | **S2** |
| GET | `/runs/today` | Runs for today (or `?date=`) for this driver | **S2** |
| GET | `/runs/{id}` | Run detail: route/stops meta, vehicle | **S2** |
| GET | `/runs/{id}/board` | Ordered stops + expected students (names/photos as policy allows) | **S2** |
| POST | `/runs/{id}/start` | Start run → `school.run_started` | **S2** |
| POST | `/runs/{id}/complete` | Complete run → `school.run_completed` | **S2** |
| POST | `/runs/{id}/stops/{stopId}/arrive` | Driver confirms arrive at stop | **S2** |
| POST | `/runs/{id}/stops/{stopId}/depart` | Driver confirms depart | **S2** |
| POST | `/runs/{id}/attendance` | `{ studentId, stopId, action: board\|alight\|absent\|no_show, at?, note? }` | **S2** |
| POST | `/runs/{id}/attendance/batch` | Offline catch-up (idempotencyKey per row) | **S2** |
| POST | `/runs/{id}/sos` | High-sev SOS → alert `school_sos` + `school.sos` (D7) | **S2** |
| POST | `/runs/{id}/positions` | Phone GPS batch | **S3b** |
| POST | `/push-tokens` | Register FCM/APNs token | **S2b** |
| DELETE | `/push-tokens/{id}` | Unregister | **S2b** |

### Run board payload (sketch)

```json
{
  "runId": "run_…",
  "status": "in_progress",
  "route": { "id": "rt_…", "name": "Morning A" },
  "vehicle": { "id": "veh_…", "label": "Bus 12" },
  "positionSource": "phone",
  "stops": [
    {
      "id": "stp_…",
      "seq": 1,
      "name": "Stop 1",
      "lat": 33.57,
      "lng": -7.62,
      "radiusM": 80,
      "windowStart": "…",
      "windowEnd": "…",
      "status": "pending",
      "students": [
        { "id": "stu_…", "displayName": "A. Benali", "photoUrl": null, "attendance": null }
      ]
    }
  ]
}
```

Medical notes: **omit** from driver payload unless tenant policy `shareMedicalWithDriver=true`.

### Phone GPS ingest

`POST /api/v1/school/driver/runs/{id}/positions` — **S3b shipped**.

- Body: `{ "positions": [{ "lat", "lng", "recordedAt?", "speedKmh?", "heading?", "altitudeM?", "accuracyM?", "idempotencyKey" }] }` (max 100; `idempotencyKey` required per point).
- `Position.ID = "pos_" + hex(sha256(tenantID + "|" + key))[:22]` — offline retry is stable.
- Pipeline `Producer` stays `"ingestion"`; `Attributes.source=mobile_driver`, `Attributes.runId=…`.
- Virtual device: `devices.kind=mobile_driver`, IMEI `MOBILE-{vehicleId}` (no Traccar mapping).
- `position_source=tracker` → **409**; `phone` allow; `hybrid` (D3) allow both and **demote** phone if hardware `last_message_at` is within 30s and not older than the phone fix.
- VCS dual-write via existing ingest `AfterPositionsTx`. Entitlement `school_transport`.

---

## Parent app — API contract

Base: `/api/v1/school/parent` — guardian JWT + entitlement on tenant.

| Method | Path | Purpose | Status |
|--------|------|---------|--------|
| POST | `/auth/magic-link/request` | Email magic-link (anti-enumeration) | **S2b** |
| POST | `/auth/magic-link/verify` | Issue parent access + refresh | **S2b** |
| POST | `/api/v1/auth/refresh` | Shared refresh (D2) | **S2b** |
| GET | `/me` | Guardian profile + linked students | **S3** |
| GET | `/students` | Linked children (display fields only) | **S3** |
| GET | `/students/{id}/today` | Today’s run status, stop, attendance snapshot | **S3** |
| GET | `/students/{id}/live` | Approx vehicle location, distance/ETA (**poll still supported**) | **S3** |
| GET | `/students/{id}/live/stream` | SSE `event: live` (same payload; `?access_token=` OK for EventSource) | **done** |
| GET | `/students/{id}/attendance` | History `?from=&to=` | **S3** |
| PATCH | `/me/preferences` | Quiet hours, event opt-ins | **S3** |
| POST | `/push-tokens` | FCM/APNs | **S2b** |
| DELETE | `/push-tokens/{id}` | Unregister | **S2b** |

### Live payload (privacy-safe)

```json
{
  "studentId": "stu_…",
  "runStatus": "in_progress",
  "vehicle": {
    "lat": 33.5712,
    "lng": -7.6221,
    "updatedAt": "…",
    "precisionM": 200
  },
  "target": {
    "kind": "stop",
    "name": "Home stop",
    "lat": 33.58,
    "lng": -7.61
  },
  "distanceM": 850,
  "etaAt": "2026-08-11T07:22:00Z",
  "etaSource": "osrm",
  "attendance": { "status": "waiting", "boardedAt": null }
}
```

Distance/ETA use OSRM free-flow roads when `OSTOUL_OSRM_URL` is set (`etaSource: "osrm"`); otherwise haversine ÷ speed (`etaSource: "haversine"`). Do not present ETAs as traffic-aware.

**Hard rules:**

- No other students’ names, photos, or stops beyond what is needed for this child’s pickup/drop.
- Location snapped to `precisionM` (reuse tracking-links precision helpers).
- 404 for unlinked `studentId` (no existence leak across tenants).

Legacy SMS web share links: **shipped** as `school_share_links` (HTTPS public live view — not job `tracking_links`). SMS delivery of the URL remains optional ops.

---

## Push notifications

| Table | Purpose | Status |
|-------|---------|--------|
| `mobile_push_tokens` | `id`, `tenant_id`, `subject_type` (`user`\|`driver_user`\|`guardian`), `subject_id`, `platform` (`ios`\|`android`), `token`, `app_id` (`fleet_manager`\|`ostoul_driver`\|`school_parent`\|`ostoul_install`), `updated_at` | **S2b** store · **M0** four apps |

Fan-out from notifications worker + school push hooks when event is guardian- or driver-relevant — **FCM HTTP v1 + APNs** when env set; no-op when unset (**S4** workers emit events; **M0** wired real sender):

| Event | Parent push | Driver push | Wave |
|-------|-------------|-------------|------|
| `school.arrival_imminent` | yes (opt-in) | no | **S4** |
| `school.student_boarded` / `alighted` | opt-in | no | S2 + notify |
| `school.missed_pickup` | yes (opt-in) | yes | **S4** |
| `school.sos` | policy | yes | **S2** |
| `school.route_deviated` | policy (`notifyParentOnDeviation`) | yes | **S4** |
| Run assigned / starts soon | no | yes | later |

Provider: FCM HTTP v1 + APNs (env-configured); stub no-op when unset. See [mobile-push.md](mobile-push.md).

Org apps register via `POST /auth/me/push-tokens` (`fleet_manager` / `ostoul_driver` / `ostoul_install`). School driver route also stores `ostoul_driver`.

---

## Admin / ostoul-web prep

- School settings: **Position source** + **corridor / arrival thresholds** + notify-parent-on-deviation — Transport settings (**S3b** + **S4**)
- Per-vehicle **school position source override** on Edit vehicle (**S5**; empty = tenant default hybrid — D3)
- Today’s runs: **tracker / phone / hybrid badge** + run detail position source (**S3b**; effective source includes vehicle override)
- **Safety** ops board: school_sos / school_missed_pickup / school_route_deviation (**S4**)
- Guardian invite + App invites admin surface (**S2b**); invite response includes `inviteUrl` + `deepLink` for QR/copy (**S5**)
- **Calendar** exceptions + **Attendance / On-time reports** (**S5**)
- Driver app onboarding checklist (assign driver user ↔ drivers row)
- Live ops: Today’s runs detail includes **attendance board** via admin `GET /school/runs/{id}/board` (**S3**)
- Feature flags / entitlement already `school_transport`

---

## Database additions (mobile-specific)

| Table | Notes | Status |
|-------|-------|--------|
| `school_guardian_auth_challenges` | Magic-link hashes, expiry | **S2b** |
| `auth_refresh_tokens` | Rotatable refresh for `user` + `guardian` | **S2b** |
| `mobile_push_tokens` | Shared with future apps | **S2b** |
| `school_guardians.last_invited_at` | Admin invite stamp | **S2b** |
| `school_guardians` prefs | quiet hours + notify_boarded/arrival/missed | **S3** |
| `devices.kind` / attrs | `mobile_driver` virtual devices | **S3b** |
| `school_tenant_settings` | `position_source`, medical share, auto-board, precision | S1 |
| `vehicles.school_position_source` | Optional per-vehicle override | **S5** |

---

## Event changes

Reuse school events from the parent plan. Positions:

| Type | Producer | Notes |
|------|----------|-------|
| `position.received` | Pipeline (`Producer: "ingestion"`) | Same type; set `Attributes.source=mobile_driver` |
| `device.online` / `offline` | optional later | Presence for phone-mode vehicles — not required for MVP |

No separate “phone position” event type.

---

## OpenAPI & versioning

- Publish paths under OpenAPI tag `SchoolDriver`, `SchoolParent` (**S2b**).
- **Required header:** `Authorization: Bearer <access_token>` on all authenticated routes.
- **Recommended header (document only; not enforced yet):** `X-Ostoul-App: school-driver/1.x` or `school-parent/1.x`.
- **EventSource:** Parent SSE may pass `?access_token=` on `/students/{id}/live/stream` only (temporary exception; org fleet `/stream/*` and `/ws/fleet` reject query JWT in production).
- Breaking changes: additive within v1; else `/api/v2`.
- Contract tests: golden JSON fixtures for board + live payloads under `internal/transport/http/v1/testdata/`.

### Rate limits (mobile)

| Surface | Limit | Notes |
|---------|-------|-------|
| Parent magic-link request/verify | Shared with auth login limiter (`OSTOUL_AUTH_LOGIN_RATE_PER_MIN`, default via config) | Per IP + email key |
| Driver phone GPS `POST …/positions` | **60 requests / minute** per `tenant:driver:run` | HTTP 429 when exceeded |
| Public school share `GET …/public/school/share/{token}` | 60 / minute per IP+token | Same bucket family as job track links |

---

## Testing (ostoul-side)

- [x] Magic-link / invite + push token trust tests (S2b)
- [x] Parent JWT on tenant without `school_transport` → 403
- [x] Parent JWT cannot use org school admin routes
- [ ] Driver cannot board student on another driver’s run *(S2 covered)*
- [x] Phone positions rejected when policy=`tracker` only *(S3b 409)*
- [x] Phone positions create `position.received` and update `vehicle_current_state` *(Pipeline dual-write)*
- [x] Same `idempotencyKey` retry does not duplicate position rows
- [x] Hybrid prefers fresher tracker fix *(30s window)*
- [x] Parent live JSON never includes other student identifiers (fuzz fixture)
- [ ] Refresh rotation invalidates old refresh *(store consume)*
- [ ] Push token isolated by tenant/subject

## Rollout

1. **F0** entitlements + approved feature docs.  
2. **S1** registry; **S2** driver run APIs.  
3. **S2b** refresh + guardian magic-link + push token store (no-op sender OK) — **done**.  
4. **S3** parent live (poll) + attendance — **done**.  
5. **S3b** phone ingest + admin position-source UI — **done**.  
6. **S5** calendar/reports + invite deep-link + per-vehicle position override — **done**.  
7. External apps against staging.

## Open questions

Resolved via parent plan D1–D10. Remaining: deep-link domain ownership; SMS OTP timing; real FCM/APNs credentials.
