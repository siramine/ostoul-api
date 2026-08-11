# Feature: School mobile apps (API & platform prep)

| Field | Value |
|-------|-------|
| **Status** | approved |
| **Owner** | platform |
| **Created** | 2026-08-11 |
| **Updated** | 2026-08-11 |
| **Related ADRs** | ADR-0001, ADR-0002, ADR-0003, ADR-0004, ADR-0005 |
| **Parent plan** | [o12-verticals-implementation-plan.md](../o12-verticals-implementation-plan.md) |

**Verified 2026-08-11:** Pipeline can accept non-Traccar positions; refresh/OTP/push/virtual-device are **platform gaps** to build before app teams integrate. Locked defaults: D1–D10 in parent plan.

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
- `POST /auth/login` → access JWT; **add** `POST /auth/refresh` (body refresh token — platform gap; D2).
- Optional later: `POST /auth/devices/register` for install revoke — not required for MVP.
- Scope: driver only sees runs where assignment `driver_id` matches JWT `driver_id`.

### Parent / guardian

- Guardians are **not** fleet org operators. New auth surface:
  - MVP (D1): `POST /api/v1/school/parent/auth/magic-link/request` + `…/verify` (email)
  - Follow-up: OTP SMS when ready
- Guardian JWT: `aud=school_parent`, claims `guardianId`, `tenantId`, linked `studentIds` (or resolve links server-side each request).
- **Entitlement:** validate tenant plan has `school_transport` using `tenantId` from token (guardian is not an org `users` row — `Billing.Require(ctx, tenantID, …)` still applies).
- Invite: Admin creates guardian + links; email deep link for Parent app.

### Tokens

| Token | Audience | TTL (suggested) |
|-------|----------|-----------------|
| Driver access | `ostoul` | 15–60 min |
| Driver refresh | `ostoul_refresh` | 30–90 days, rotatable |
| Parent access | `school_parent` | 15–60 min |
| Parent refresh | `school_parent_refresh` | 30–90 days |

---

## Driver app — API contract

Base: `/api/v1/school/driver` — JWT Driver + entitlement `school_transport`.

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/me` | Profile, assigned vehicle, phone-tracking eligibility |
| GET | `/runs/today` | Runs for today (or `?date=`) for this driver |
| GET | `/runs/{id}` | Run detail: route polyline/stops, windows, vehicle |
| GET | `/runs/{id}/board` | Ordered stops + expected students (names/photos as policy allows) |
| POST | `/runs/{id}/start` | Start run → `school.run_started` |
| POST | `/runs/{id}/complete` | Complete run |
| POST | `/runs/{id}/stops/{stopId}/arrive` | Driver confirms arrive at stop |
| POST | `/runs/{id}/stops/{stopId}/depart` | Driver confirms depart |
| POST | `/runs/{id}/attendance` | `{ studentId, stopId, action: board\|alight\|absent\|no_show, at?, note? }` |
| POST | `/runs/{id}/attendance/batch` | Offline catch-up (idempotencyKey per row) |
| POST | `/runs/{id}/sos` | High-sev SOS |
| POST | `/runs/{id}/positions` | Phone GPS batch (see below) |
| POST | `/push-tokens` | Register FCM/APNs token |
| DELETE | `/push-tokens/{id}` | Unregister |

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

`POST /api/v1/school/driver/runs/{id}/positions`

```json
{
  "positions": [
    {
      "idempotencyKey": "drv_run_…_ts_…",
      "lat": 33.57,
      "lng": -7.62,
      "speedKmh": 28.5,
      "heading": 180,
      "accuracyM": 12,
      "recordedAt": "2026-08-11T07:15:01Z"
    }
  ]
}
```

**Server behavior:**

1. Reject unless run is `in_progress` and caller is assigned driver.
2. Reject unless tenant/vehicle policy allows phone source (`phone` or `hybrid`).
3. Resolve **virtual device** — `devices.kind=mobile_driver`, IMEI `MOBILE-{vehicleId}`, bound to `vehicle_id`; auto-provision on first use; **no** Traccar mapping.
4. Map each sample → `telemetry.Position`:
   - `ID` = stable hash of `idempotencyKey` (see parent plan §5.7) so offline retries do not duplicate
   - `Attributes.source=mobile_driver`, `Attributes.runId=…`
5. Call `ingestion.Pipeline.HandlePositions` (envelope `Producer` stays `"ingestion"`; source is in attributes).
6. Rate limit: default **max 1 point / 2s / vehicle**; batch max 50; reject future skew > 2m; drop or flag accuracyM > policy (e.g. 100m).
7. **Hybrid:** if hardware device has fresher fix within `N` seconds (default 30), ignore phone sample.

Offline: app queues locally; batch POST with stable `idempotencyKey`.

---

## Parent app — API contract

Base: `/api/v1/school/parent` — guardian JWT + entitlement on tenant.

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/me` | Guardian profile + linked students |
| GET | `/students` | Linked children (display fields only) |
| GET | `/students/{id}/today` | Today’s run status, stop, attendance snapshot |
| GET | `/students/{id}/live` | Approx vehicle location, distance/ETA to **their** stop or home (**v1 primary**) |
| GET | `/students/{id}/live/stream` | SSE (follow-up; poll live every 5–10s for MVP — D9) |
| GET | `/students/{id}/attendance` | History `?from=&to=` |
| GET | `/students/{id}/notifications` | In-app notification inbox (optional) |
| PATCH | `/me/preferences` | Quiet hours, event opt-ins |
| POST | `/push-tokens` | FCM/APNs |
| DELETE | `/push-tokens/{id}` | Unregister |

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
  "attendance": { "status": "waiting", "boardedAt": null }
}
```

**Hard rules:**

- No other students’ names, photos, or stops beyond what is needed for this child’s pickup/drop.
- Location snapped to `precisionM` (reuse tracking-links precision helpers).
- 404 for unlinked `studentId` (no existence leak across tenants).

Legacy SMS web share links: **deferred** (D6). If needed later, add `school_share_links` — do **not** reuse job-scoped `tracking_links` (FK to `jobs`). Reuse only `SnapCoordinate` precision helpers from `internal/trackinglinks`.

---

## Push notifications

| Table | Purpose |
|-------|---------|
| `mobile_push_tokens` | `id`, `tenant_id`, `subject_type` (`driver_user`\|`guardian`), `subject_id`, `platform` (`ios`\|`android`), `token`, `app_id` (`school_driver`\|`school_parent`), `updated_at` |

Fan-out from existing notifications worker when event is guardian- or driver-relevant:

| Event | Parent push | Driver push |
|-------|-------------|-------------|
| `school.arrival_imminent` | yes | no |
| `school.student_boarded` / `alighted` | opt-in | no |
| `school.missed_pickup` | yes | yes |
| `school.sos` | policy | yes |
| `school.route_deviated` | policy | yes |
| Run assigned / starts soon | no | yes |

Provider: FCM HTTP v1 + APNs (env-configured); stub no-op when unset.

---

## Admin / ostoul-web prep

- School settings: **Position source** per tenant or per vehicle (`tracker` / `phone` / `hybrid`)
- Guardian invite + deep-link QR
- Driver app onboarding checklist (assign driver user ↔ drivers row)
- Live ops: see whether run is on tracker vs phone (`positionSource` badge)
- Feature flags / entitlement already `school_transport`

---

## Database additions (mobile-specific)

| Table | Notes |
|-------|-------|
| `school_guardian_auth_challenges` | OTP hashes, expiry |
| `school_guardian_sessions` / refresh rows | Or extend `auth_tokens` with purpose |
| `mobile_push_tokens` | Shared with future apps |
| `devices.kind` / attrs | `mobile_driver` virtual devices |
| `school_tenant_settings` | `position_source`, medical share, auto-board, precision |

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

- Publish paths under OpenAPI tag `SchoolDriver`, `SchoolParent`.
- Mobile apps pin `X-Ostoul-App: school-driver/1.x` / `school-parent/1.x`.
- Breaking changes: additive within v1; else `/api/v2`.
- Contract tests: golden JSON fixtures for board + live payloads.

---

## Testing (ostoul-side)

- [ ] Driver cannot board student on another driver’s run
- [ ] Phone positions rejected when policy=`tracker` only
- [ ] Phone positions create `position.received` and update `vehicle_current_state`
- [ ] Same `idempotencyKey` retry does not duplicate position rows
- [ ] Hybrid prefers fresher tracker fix
- [ ] Parent live JSON never includes other student identifiers (fuzz fixture)
- [ ] Magic-link / OTP rate-limited; refresh rotation invalidates old refresh
- [ ] Push token isolated by tenant/subject
- [ ] Parent JWT on tenant without `school_transport` → 403

## Rollout

1. **F0** entitlements + approved feature docs.  
2. **S1** registry; **S2** driver run APIs (apps can mock auth briefly).  
3. **S2b** refresh + guardian magic-link + push token store (no-op sender OK).  
4. **S3** parent live (poll) + attendance; **S3b** phone ingest.  
5. External apps against staging; admin position-source UI in S5.

## Open questions

Resolved via parent plan D1–D10. Remaining: deep-link domain ownership; SMS OTP timing; SSE timing.
