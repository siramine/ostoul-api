# Ostoul Mobile — Four Apps Implementation Plan

**Status:** approved — 2026-08-18 (D1–D20 + §6–§9 feature buckets; no ID flips)  
**Created:** 2026-08-18  
**Updated:** 2026-08-18  
**Repos:** `ostoul-manager` · `ostoul-driver` · `ostoul-guardian` · `ostoul-installer` (standalone Expo apps) · ostoul-api (contracts, gaps) · ostoul-web stays the desktop system of record  
**Related:** [README.md](README.md) (doc index) · [school-mobile-apps.md](features/school-mobile-apps.md) · [ops-pwa.md](features/ops-pwa.md) · [device-installation-workflow.md](features/device-installation-workflow.md) · [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md) · [o13-verticals-implementation-plan.md](o13-verticals-implementation-plan.md) · [ui-enhancement-plan.md](ui-enhancement-plan.md) · [entitlement-matrix.md](api/entitlement-matrix.md) · [competitive-implementation-plan.md](competitive-implementation-plan.md)

This plan **does not replace ostoul-web**. Desktop still owns catalog CRUD, map-first route editors, billing, SSO, custom roles, and dense reports. The four apps are **field and glance** clients: one day’s work, one thumb, one honest number.

School **driver** work lives in **Ostoul Driver** (not a fifth store listing). School **parent** is **Ostoul Guardian**. That supersedes the “two school-only native repos” sketch in O12 for *product packaging*; the existing `/school/driver/*` and `/school/parent/*` contracts stay.

**Confirmation log**

| Date | Decision |
|------|----------|
| 2026-08-18 | D2 Expo/RN locked |
| 2026-08-18 | D8 Fleet Manager immobilize request+approve IN |
| 2026-08-18 | D17 Guardian SMS OTP IN v1 |
| 2026-08-18 | D18 Block driver POD/stop complete on open cold excursion IN |
| 2026-08-18 | D19 Guardian “I’m at the stop” chip IN (no parent GPS trail) |
| 2026-08-18 | D20 Driver in-app turn-by-turn IN |
| 2026-08-18 | **Approved:** remaining §6–§9 IDs accepted as proposed (no flips). Plan status → approved. |
| 2026-08-18 | Delivery = four repos `ostoul-manager` · `ostoul-driver` · `ostoul-guardian` · `ostoul-installer` (not a mobile monorepo). |
| 2026-08-18 | Product mark locked: orange Q + cream road on charcoal `#141419`. Store/splash/login use `assets/icon.png` (same file in all four apps). ostoul-web uses `public/ostoul-logo.png`. Do not redraw a compass. |
| 2026-08-27 | **M4 Installer client** shipped in `ostoul-installer` (checklist, scan, stock, signals, report, offline outbox). API gaps in §11 remain open (`assignedUserId`/my-queue, Installer role, typed photo slots). |

---

## How to change this plan

Buckets are **approved 2026-08-18**. Override only by editing this file and appending the confirmation log.

| Bucket | Meaning |
|--------|---------|
| **IN** | Build in v1 (waves M0–M7 below) |
| **LATER** | Designed, not in first store release |
| **OUT** | Will not build unless you override |

Do not start M1 until M0 API gaps in §11 are ticketed. M3 Guardian and M4 Installer may start after M0.

---

## 1. Goal

Ship four store products that make Ostoul a complete operating system in the field:

| App | Store name | Audience | Auth | Job in one sentence |
|-----|------------|----------|------|---------------------|
| **Fleet Manager** | Ostoul Fleet | Admin, Dispatcher, Manager, Viewer | Org JWT | See the fleet, kill exceptions, assign work, never invent a second office. |
| **Driver** | Ostoul Driver | `RoleDriver` (and lot/field techs linked as drivers) | Org JWT + `driver_id` | Execute **today’s** assigned work across every entitled vertical. |
| **Guardian** | Ostoul Guardian | School guardians | `aud=school_parent` | One child, one bus, privacy-safe live + attendance. |
| **Installer** | Ostoul Install | Hardware techs (`install_workflow`) | Org JWT | Put a box on a vehicle and prove it reports. |

**Sellable claim:** a tenant on Professional+ can run school mornings, waste afternoons, and refrigerated jobs from the **same two operator apps**, with modules appearing from entitlements + today’s assignments — not from a settings maze.

---

## 2. Locked defaults (approved 2026-08-18 — override only by explicit decision)

| # | Topic | Default |
|---|--------|---------|
| **D1** | Store listings | Exactly **four**. School driver is a **mode** inside Ostoul Driver. |
| **D2** | Stack | **LOCKED 2026-08-18: Expo (React Native)** iOS + Android. Shared `packages/ostoul-sdk` generated from OpenAPI. Design tokens ported from ostoul-web (cream / terracotta / Source Serif where the OS allows; system UI font on chrome). |
| **D3** | ostoul-web PWA | **Keep** as desktop + emergency phone shell. Native apps do not delete W9. |
| **D4** | Module visibility | `GET /billing/subscription` entitlements **and** “do I have work today in this vertical?” Idle verticals stay out of the tab bar (search can still find them). |
| **D5** | Driver home | **My Day** timeline — not a skinny dispatcher. School run, jobs, waste run, FS tickets stack by start time. |
| **D6** | Manager home | **Needs attention** — exceptions, SOS, excursions, misses, overdue, stolen — then map. Not 80 nav items. |
| **D7** | Guardian privacy | Never other students’ names, photos, or stops. Location snapped (`precisionM`). 404 on unlinked child. |
| **D8** | Immobilize | **LOCKED:** Fleet Manager may **request and approve/restore** (FaceID + type plate); two-person + speed gate still apply. **No** immobilize in Driver / Guardian / Installer. |
| **D9** | Phone GPS | Driver publishes GPS when tenant/vehicle policy allows (`phone` / `hybrid`). School path already exists; **generalize** to assigned vehicle for dispatch/waste (new API, M5). |
| **D10** | Push | Real **FCM + APNs**. `mobile_push_tokens.app_id`: `fleet_manager` \| `ostoul_driver` \| `school_parent` \| `ostoul_install`. (Rename guardian token `school_parent` kept for API compat; store name is Guardian.) |
| **D11** | Offline | Driver + Installer: Indexed/SQLite outbox, `Idempotency-Key`. Manager: last-map + last-exceptions cache, **no** create-job queue in v1. Guardian: last live snapshot + attendance. |
| **D12** | Locales | **en / fr / ar** + RTL. Africa/Casablanca default. MAD where money shows. |
| **D13** | Deep links | `ostoul://` + HTTPS app links. Guardian invite already returns `deepLink`. Header `X-Ostoul-App: fleet-manager/1.x` etc. |
| **D14** | Shared devices | Driver and Installer: PIN/biometric **switch user** + encrypted store wipe on logout. |
| **D15** | Not in v1 | Video/ADAS, HOS/ELD, taxi marketplace, renter consumer login, in-app chat, payments, native customer tracking app, route-optimization **solver** (OSRM table suggest OK). |
| **D16** | Morocco field reality | WhatsApp / `tel:` handoff, low bandwidth (photo compression), Google Maps / Waze as **fallback**, poor GPS in medinas (accuracy honesty). |
| **D17** | Guardian auth | **LOCKED 2026-08-18:** email magic-link **and SMS OTP in v1** (Twilio). Magic-link remains fallback. |
| **D18** | Cold complete | **LOCKED 2026-08-18:** Driver **cannot complete POD / stop** while an **open** cold-chain excursion exists on that job/vehicle (override = dispatcher). |
| **D19** | At-stop | **LOCKED 2026-08-18:** Guardian **I’m at the stop** → chip on the assigned driver’s school board (opt-in; no live parent GPS trail). |
| **D20** | Navigation | **LOCKED 2026-08-18:** Driver **in-app turn-by-turn** in v1 (MapLibre + OSRM). External Maps/Waze remains a fallback sheet. |

---

## 3. Responsibility borders

```text
                    CREATE / CONFIGURE              EXECUTE                    CONSUME
School routes       Fleet (web editor) + FM view    Driver board/attend        Guardian live
Waste routes        Fleet web editor                Driver service/skip        (public report later)
Jobs / last-mile    FM create/assign/ETA link       Driver POD / status        Public /t/:token
Field service       FM preset job + SLA             Driver proof pack          Public tracking
Cold-chain          FM thresholds / ack             Driver temp badge + door   (no consumer app)
Construction        FM worksites / ack movement     Driver on-site / idle      —
Rental              FM checkout/return/stolen       Driver lot photos if assigned  (no renter app)
Install             FM/web create session           Installer checklist        Report PDF/HTML
Immobilize          FM request + approve            Hardware                   —
Billing / SSO / IAM ostoul-web only                 —                          —
```

**Driver never:** creates jobs, draws routes, invites guardians, approves immobilize, sees other drivers’ boards, edits thresholds, blacklists renters.

**Manager never:** boards students, submits POD as the driver of record, fakes GPS, completes an install without being the tech (can **watch** live signals).

**Guardian never:** org login, map of the whole fleet, chat with the driver in v1 (privacy + abuse).

**Installer never:** fleet dispatch, student data, rental PII beyond plate/vehicle for the session.

---

## 4. Architecture

```mermaid
flowchart TB
  subgraph Stores["Store listings"]
    FM[Ostoul Fleet]
    DR[Ostoul Driver]
    GR[Ostoul Guardian]
    IN[Ostoul Install]
  end

  subgraph SDK["packages/ostoul-sdk"]
    AUTH[refresh + MFA + secure storage]
    ENT[entitlements + day modules]
    PUSH[FCM/APNs tokens]
    Q[offline outbox]
  end

  subgraph API["ostoul-api"]
    ME["GET /me/day  NEW"]
    SCHD["/school/driver/*"]
    SCHP["/school/parent/*"]
    JOB["/jobs* /drivers/me/jobs"]
    WST["/waste/runs*"]
    CC["/cold-chain/*"]
    CX["/construction/*"]
    FS["/field-service/*"]
    RNT["/rental/*"]
    INS["/installations*"]
    POS["POST …/positions → Pipeline"]
  end

  FM --> SDK --> API
  DR --> SDK
  GR --> AUTH
  GR --> SCHP
  IN --> INS
  DR --> ME
  DR --> SCHD
  DR --> JOB
  DR --> WST
  DR --> POS
```

**New API (v1 gaps)** — see §11. Until those land, apps use existing endpoints and compose “My Day” on the client (acceptable for M1 only).

---

## 5. Shared platform (all four apps)

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| SH-AUTH-1 | Login, refresh rotate, logout, revoke-all | **IN** | Same JSON-body refresh as school D2 |
| SH-AUTH-2 | MFA TOTP + backup codes | **IN** | Org users; Guardian **OUT** for v1 |
| SH-AUTH-3 | SSO / OIDC | **LATER** | Enterprise; web works; native ASWebAuthenticationSession |
| SH-AUTH-4 | Biometric unlock of refresh token | **IN** | Local only |
| SH-AUTH-5 | Invite accept (`/auth/accept-invite`) | **IN** | Fleet + Install + Driver |
| SH-PUSH-1 | Register/unregister push token | **IN** | Real FCM/APNs (today school send path is stub) |
| SH-PUSH-2 | Notification preferences | **IN** | Quiet hours; Guardian already has prefs |
| SH-I18N-1 | en / fr / ar + RTL layout | **IN** | |
| SH-NET-1 | Offline banner, retry, photo resize | **IN** | |
| SH-SEC-1 | Certificate pinning optional | **LATER** | |
| SH-SEC-2 | Screenshot block on Guardian live + student photos | **IN** | Flag per tenant |
| SH-BRAND-1 | Tenant logo on splash / header | **IN** | `org_branding` when set |
| SH-DEV-1 | `X-Ostoul-App` + version in crash reports | **IN** | |
| SH-CHAT-1 | In-app chat | **OUT** | Use WhatsApp / tel: |
| SH-PAY-1 | Payments in app | **OUT** | Stripe stays web |

---

## 6. Ostoul Fleet Manager

**Chrome:** bottom tabs **Now · Map · Work · Inbox · More**. Viewer is read-only. Branch filter when `branches` entitlement.

### 6.1 Now (home)

| ID | Feature | Bucket | Vertical |
|----|---------|--------|----------|
| FM-NOW-1 | **Needs attention** stack: SOS, critical alerts, SLA breach, cold excursion, waste misses, school missed pickup, rental stolen/overdue, immobilize failed, stale devices | **IN** | all entitled |
| FM-NOW-2 | One-line fleet pulse: online / moving / idle / offline (honest counts) | **IN** | fleet |
| FM-NOW-3 | Today’s work counts: open jobs, school runs in progress, waste runs %, FS at-risk SLA | **IN** | dispatch + verticals |
| FM-NOW-4 | Tap row → vehicle/job/run with **Call / WhatsApp** driver | **IN** | — |
| FM-NOW-5 | Pull-to-refresh + silent push wake | **IN** | — |
| FM-NOW-6 | Home-screen widget (iOS/Android): exceptions count | **LATER** | — |
| FM-NOW-7 | “Shift briefing” generated from overnight alerts (3 bullets) | **LATER** | — |

### 6.2 Map

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| FM-MAP-1 | Live map, clusters, search plate/driver | **IN** | SSE positions + poll fallback |
| FM-MAP-2 | Filters: presence, fleet, **vertical** (school / waste / reefer / construction / rental-out) | **IN** | |
| FM-MAP-3 | Vehicle sheet: driver, ignition, speed, last fix age, job/run chip | **IN** | |
| FM-MAP-4 | Reefer color by probe vs setpoint (`cold_chain`) | **IN** | honesty if no `cap_temp` |
| FM-MAP-5 | School run overlay: next stop + occupancy | **IN** | |
| FM-MAP-6 | Waste run % complete polyline | **IN** | |
| FM-MAP-7 | Construction: worksite geofences + idle assets | **IN** | |
| FM-MAP-8 | Follow vehicle 15/30/60 min (push on stop / geofence / SOS) | **IN** | new lightweight follow API or client timer + existing stream |
| FM-MAP-9 | Draw geofence | **LATER** | web remains source of truth |
| FM-MAP-10 | Traffic-aware ETAs | **OUT** | OSRM is free-flow; stay honest |
| FM-MAP-11 | 3D buildings / satellite | **LATER** | |

### 6.3 Work (dispatch + vertical ops)

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| FM-WRK-1 | Jobs list, create simple job (customer, stops from map pin / address search), assign, start/fail from desk | **IN** | not CSV import |
| FM-WRK-2 | Assign gates surfaced (licence, DVIR OOS, capacity) | **IN** | existing 409 blockers |
| FM-WRK-3 | Create **tracking link**, share SMS/WhatsApp | **IN** | `tracking_links` |
| FM-WRK-4 | Field-service: board by SLA, create from **preset**, proof-pack download | **IN** | |
| FM-WRK-5 | School: today’s runs, live board (read), start/complete as ops override, safety board | **IN** | driver still owns attendance |
| FM-WRK-6 | School: invite guardian (copy link / QR) | **IN** | |
| FM-WRK-7 | Waste: today’s runs, assign, generate for date, misses list | **IN** | route geometry edit stays web |
| FM-WRK-8 | Cold-chain: live probes, ack excursion, job profile strip | **IN** | channel CRUD **LATER** (web) |
| FM-WRK-9 | Construction: utilization today, ack movement events | **IN** | worksite draw **LATER** (web) |
| FM-WRK-10 | Rental: today’s checkouts/returns, overdue, stolen, availability search | **IN** | |
| FM-WRK-11 | Rental: **yard checkout / return wizard** (photos, odo, energy, damage, renter review) | **IN** | this is the phone-shaped rental loop |
| FM-WRK-12 | Rental: declare stolen + optional immobilize request | **IN** | D8 |
| FM-WRK-13 | Immobilize request / approve / restore (FaceID + type plate) | **IN** | Enterprise + `immobilize`; two-person policy honored |
| FM-WRK-14 | Recurring dispatch schedules | **LATER** | web |
| FM-WRK-15 | CSV job import | **OUT** | web |
| FM-WRK-16 | Optimize stop order (OSRM table ≤12) + apply | **IN** | existing API; show “free-flow, not traffic” |

### 6.4 Alerts, reliability, people

| ID | Feature | Bucket |
|----|---------|--------|
| FM-ALT-1 | Alert list, ack, resolve, assign, notes | **IN** |
| FM-ALT-2 | Bulk ack from Now | **IN** |
| FM-REL-1 | Reliability: stale / no-GPS / no-power; “create install session” CTA | **IN** |
| FM-PPL-1 | Driver card: phone, safety score, documents expiry | **IN** |
| FM-PPL-2 | Coaching item create | **LATER** |
| FM-PPL-3 | Full driver HR / training CRUD | **OUT** | web |

### 6.5 More

| ID | Feature | Bucket |
|----|---------|--------|
| FM-MOR-1 | Inbox (in-app notifications) | **IN** |
| FM-MOR-2 | Trips: today’s list + playback | **IN** |
| FM-MOR-3 | Fuel variance glance | **LATER** |
| FM-MOR-4 | Exports, billing, users, SSO, webhooks, DLQ | **OUT** | web |
| FM-MOR-5 | Org / branch switch | **IN** |
| FM-MOR-6 | Device reboot / configure | **LATER** | dangerous; keep web + Installer |

**Fleet Manager v1 is complete when:** a dispatcher can run a mixed Atlas-style day (jobs + one vertical) from a phone without opening ostoul-web, except to draw a new route or change billing.

---

## 7. Ostoul Driver

**Chrome:** **My Day · Navigate · Vehicle · Inbox**. SOS is a hardware-style hold on every screen when school run is active (and optional for other verticals).

**Module rule:** a vertical appears on My Day only if (entitlement) **and** (assignment today **or** in-progress). A school-only driver never sees waste chrome.

### 7.1 Platform (every driver)

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| DR-DAY-1 | **My Day** timeline (time-ordered cards) | **IN** | compose `/drivers/me/jobs` + school today + waste assigned + shifts |
| DR-DAY-2 | Unified `GET /drivers/me/day` | **IN** | API gap §11; client compose until then |
| DR-DAY-3 | Start shift / end shift | **IN** | `driver-shifts` |
| DR-DAY-4 | End-of-day wrap: remaining stops, open defects, fuel prompt, unsigned POD | **IN** | |
| DR-DAY-5 | “I’m delayed” → dispatcher push + optional tracking-link honesty | **IN** | small new event or reuse job notes |
| DR-DAY-6 | Break timer (not legal HOS) | **IN** | local + shift note |
| DR-VEH-1 | Assigned vehicle sheet: plate, photo, odo, fuel probe %, temp badge | **IN** | |
| DR-DVIR-1 | Pre-trip DVIR; OOS blocks start | **IN** | existing `/dvir` |
| DR-DVIR-2 | Defect photo + severity | **IN** | |
| DR-FUEL-1 | Log refill + receipt photo | **IN** | |
| DR-NAV-1 | Navigate-to-stop: Google Maps / Waze / Apple Maps sheet | **IN** | fallback if in-app routing fails |
| DR-NAV-2 | In-app turn-by-turn (MapLibre + OSRM, free-flow honesty) | **IN** | **LOCKED** D20 |
| DR-NAV-3 | Offline map tiles for today’s corridor | **LATER** | |
| DR-GPS-1 | Background GPS while work is in_progress | **IN** | school ingest exists; generalize D9 |
| DR-GPS-2 | Accuracy chip (“±25 m”) — never fake | **IN** | |
| DR-OFF-1 | Offline queue: job status, DVIR, POD, attendance batch, waste service, fuel | **IN** | extend W9 |
| DR-SOS-1 | Hold-to-SOS, 5-second undo, high-sev alert | **IN** | school SOS exists; **general** SOS for any in-progress work (**new** alert type `driver_sos`) |
| DR-PIN-1 | Shared-tablet driver PIN switch | **IN** | |
| DR-MSG-1 | Inbox + call dispatcher | **IN** | |
| DR-SAFE-1 | Today’s safety score (read-only) | **LATER** | |
| DR-HOS-1 | ELD / HOS | **OUT** | |
| DR-CAM-1 | Dashcam / ADAS | **OUT** | |

### 7.2 Dispatch / last-mile jobs

| ID | Feature | Bucket |
|----|---------|--------|
| DR-JOB-1 | Assigned jobs, status in_progress / complete / fail + failure reason | **IN** |
| DR-JOB-2 | Stop arrive / complete / skip | **IN** |
| DR-JOB-3 | POD: photo, signature, geo stamp, barcode/QR | **IN** |
| DR-JOB-4 | Customer phone / WhatsApp from job (no extra PII) | **IN** |
| DR-JOB-5 | Hitch / unhitch asset | **IN** | existing hitch |
| DR-JOB-6 | Reorder own stops | **OUT** | dispatcher / optimize API |

### 7.3 School (entitlement `school_transport`)

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| DR-SCH-1 | Today’s runs, start / complete | **IN** | existing APIs |
| DR-SCH-2 | Ordered stop board, arrive / depart | **IN** | |
| DR-SCH-3 | Attendance: board / alight / absent / no-show | **IN** | D4 confirm-only |
| DR-SCH-4 | **All boarded** one-swipe with undo | **IN** | batch attendance |
| DR-SCH-5 | Student photo + first name; medical **only** if policy | **IN** | |
| DR-SCH-6 | Phone GPS on run | **IN** | S3b |
| DR-SCH-7 | SOS | **IN** | school_sos |
| DR-SCH-8 | Night / cab mode (dim, large type) | **IN** | |
| DR-SCH-9 | Spoken stop name (TTS) on approach | **IN** | creative; local TTS |
| DR-SCH-10 | “Parent at stop” chip from Guardian | **IN** | **LOCKED** D19; no parent GPS trail |
| DR-SCH-11 | In-run chat with parents | **OUT** | |

### 7.4 Waste (`waste`)

| ID | Feature | Bucket |
|----|---------|--------|
| DR-WST-1 | Assigned run, start / complete | **IN** |
| DR-WST-2 | Stop service + optional evidence photo | **IN** |
| DR-WST-3 | Skip with reason (blocked, not-out, flooded, access) | **IN** | may extend skip payload |
| DR-WST-4 | Dwell auto-verify honesty (“GPS says you were here”) | **IN** | server already dwells |
| DR-WST-5 | Contamination / extra-bag note | **LATER** | new field |
| DR-WST-6 | NFC tap bin | **OUT** | v1 |

### 7.5 Field service (`field_service`)

| ID | Feature | Bucket |
|----|---------|--------|
| DR-FS-1 | Job card with SLA countdown | **IN** |
| DR-FS-2 | Proof pack photos + signature | **IN** |
| DR-FS-3 | Parts used / “needs return visit” | **LATER** | job notes first |
| DR-FS-4 | Show customer tracking is live (nudge) | **IN** | |

### 7.6 Cold-chain (`cold_chain`)

| ID | Feature | Bucket |
|----|---------|--------|
| DR-CC-1 | Live temp/humidity/door on job + vehicle | **IN** | |
| DR-CC-2 | Excursion banner; cannot **ignore** — must ack or call | **IN** | |
| DR-CC-3 | Driver ack excursion | **IN** | reuse ack API if PermDriverWrite allowed — else new |
| DR-CC-4 | Door-open coaching (“close doors, cooling”) | **IN** | local + existing alert |
| DR-CC-5 | Block POD / stop complete while excursion **open** | **IN** | **LOCKED** D18; dispatcher override |

### 7.7 Construction (`construction`)

| ID | Feature | Bucket |
|----|---------|--------|
| DR-CX-1 | “On site” — assigned worksite, hours today | **IN** | |
| DR-CX-2 | Idle nudge after N minutes | **IN** | server alert + local |
| DR-CX-3 | Unauthorized movement — driver explanation note | **IN** | |
| DR-CX-4 | Attachment / implement tracking | **LATER** | CX4 |

### 7.8 Rental (`rental`) — only if driver is the lot/field agent

| ID | Feature | Bucket |
|----|---------|--------|
| DR-RNT-1 | Assigned checkout/return tasks (photos, odo, energy) | **IN** | same wizard as FM-WRK-11, driver-scoped |
| DR-RNT-2 | Stolen / immobilize | **OUT** | manager |

**Driver v1 is complete when:** a mixed-entitlement driver can finish a school AM run, a cold job, and a waste PM run offline-tolerant, without seeing verticals they are not working today.

---

## 8. Ostoul Guardian

Consumer app. Email magic-link **and SMS OTP in v1** (D17). No org password.

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| GR-ONB-1 | Invite deep link / QR from school | **IN** | S5 `inviteUrl` |
| GR-ONB-2 | Magic-link request + verify | **IN** | |
| GR-ONB-3 | SMS OTP | **IN** | **LOCKED** D17; Twilio |
| GR-ME-1 | Linked children switcher | **IN** | |
| GR-TOD-1 | Today: run status, stop name, window, attendance | **IN** | |
| GR-LIV-1 | Live map: snapped bus, child’s stop only, ETA | **IN** | poll + SSE |
| GR-LIV-2 | Distance honesty (“about 8 min, road estimate”) | **IN** | free-flow |
| GR-LIV-3 | **Walk-to-stop** countdown when bus is `arrival_imminent` | **IN** | creative; local geofence of *home/stop* |
| GR-LIV-4 | Home-screen widget: ETA | **LATER** | |
| GR-ATT-1 | Attendance history | **IN** | |
| GR-CAL-1 | No-service days from calendar exceptions | **IN** | may need parent-safe calendar API (gap) |
| GR-PSH-1 | Push: boarded, alighted, imminent, missed, SOS **policy**, deviation **policy** | **IN** | S4 events; real send |
| GR-PRF-1 | Quiet hours, event opt-ins | **IN** | |
| GR-PRF-2 | Jummah / Ramadan quiet templates | **IN** | creative presets on top of quiet hours |
| GR-SHR-1 | Share-link for spouse without app | **IN** | existing public share |
| GR-STOP-1 | “I’ll be late to the stop” note to school ops | **LATER** | new |
| GR-STOP-2 | “I’m at the stop” → driver board chip | **IN** | **LOCKED** D19; timestamp + stopId only — **no** parent live GPS |
| GR-SOS-1 | Guardian SOS | **OUT** | call school; do not duplicate driver SOS |
| GR-CHAT-1 | Chat with driver | **OUT** | |
| GR-PAY-1 | Fees / payments | **OUT** | |
| GR-SCR-1 | Screenshot block on live | **IN** | SH-SEC-2 |
| GR-OTH-1 | Other students / full route | **OUT** | |

**Guardian v1 is complete when:** a parent invited by QR sees today’s bus, gets boarded + 500 m imminent push, and never sees another child.

---

## 9. Ostoul Installer

**Chrome:** **Today · Scanner · Stock · Inbox**. Large checklist. Works in yards with bad Wi-Fi.

| ID | Feature | Bucket | Notes |
|----|---------|--------|-------|
| IN-DAY-1 | Assigned / nearby install sessions | **IN** | list API exists; **assign-to-me** may need patch |
| IN-DAY-2 | Yard radar: map vehicles due for install using last GPS | **IN** | creative; fleet positions + session vehicle |
| IN-SES-1 | Create draft `{deviceId, vehicleId}` / start / complete pass-fail | **IN** | |
| IN-SES-2 | Checklist: IMEI → vehicle → assign → comms → GPS → ext power → ignition → photos | **IN** | existing steps |
| IN-SES-3 | Live signal refresh (GSM, battery, sats, power) | **IN** | |
| IN-SES-4 | **Walk-around GPS test**: 20 m loop, plot drift, pass if accuracy < N | **IN** | creative; client-side + photos |
| IN-SCN-1 | Scan IMEI / QR / barcode | **IN** | |
| IN-SCN-2 | Scan SIM ICCID; VIN / plate OCR assist | **IN** | VIN OCR **LATER** if weak |
| IN-PHO-1 | Guided photos: plate, VIN, device, antenna, power tap, SIM tray | **IN** | typed photo slots (may extend checklist JSON) |
| IN-PHO-2 | Customer sign-off signature | **IN** | |
| IN-STK-1 | Van stock: reserve / assign hardware + SIM | **IN** | `hardware_stock` |
| IN-STK-2 | Fail → open RMA | **IN** | `warranty` / `rma` |
| IN-DOC-1 | Device-model wiring notes / capability flags | **IN** | `hardware_catalog` |
| IN-CC-1 | Extra steps if vehicle is cold-chain (probe, door switch) | **IN** | entitlement-aware checklist |
| IN-IM-1 | Immobilizer loop test if `capImmobilize` | **LATER** | dangerous |
| IN-OTA-1 | Trigger configure / reboot | **IN** | existing device commands |
| IN-OFF-1 | Offline checklist + photo queue | **IN** | |
| IN-RPT-1 | HTML report share / PDF | **IN** | HTML now; PDF **LATER** |
| IN-TCK-1 | Open support ticket from failed session | **IN** | `support` |
| IN-NAV-1 | Navigate to vehicle last known | **IN** | |
| IN-ROL-1 | Dedicated Installer role | **IN** | API gap; until then Write + `install_workflow` |

**Installer v1 is complete when:** a tech can scan a box in a Casablanca yard, complete the checklist with live first-position, and leave a signed report without a laptop.

---

## 10. Push matrix (v1)

| Event / situation | Fleet | Driver | Guardian | Installer |
|-------------------|:----:|:------:|:--------:|:---------:|
| `school.sos` / `driver_sos` | yes | yes (ack) | policy | no |
| `school.arrival_imminent` | no | no | yes | no |
| Guardian at-stop | no | yes (chip) | confirm | no |
| `school.student_boarded` | no | no | opt-in | no |
| `school.missed_pickup` | yes | yes | opt-in | no |
| Job assigned / SLA 15 min | yes | yes | no | no |
| Cold excursion | yes | yes (assigned vehicle) | no | no |
| Waste miss | yes | yes | no | no |
| Rental stolen / overdue | yes | no | no | no |
| Immobilize failed | yes | no | no | no |
| Device never reported (install) | yes | no | no | yes |
| First position after install | no | no | no | yes |
| DVIR OOS | yes | yes | no | no |

---

## 11. ostoul-api gaps (must ship with the apps)

| Gap | Why | Wave |
|-----|-----|------|
| `GET /drivers/me/day` | One payload: shifts, jobs, school runs, waste runs, FS SLA, vehicle, GPS policy | M1 |
| `POST /drivers/me/positions` | Phone GPS for any assigned vehicle (school path already run-scoped) | M5 |
| `app_id` values + FCM/APNs **send** (not store-only) | Four apps | M0 |
| `driver_sos` alert + `POST /drivers/me/sos` | SOS outside school | M1 |
| Driver-scoped positions stream | Driver map must not leak fleet | M1 |
| Skip reason enum on waste | DR-WST-3 | M5 |
| Guardian SMS OTP (`/school/parent/auth/otp/*`) | GR-ONB-3 / D17 | M3 |
| `POST /school/parent/students/{id}/at-stop` + board chip | GR-STOP-2 / DR-SCH-10; **no** parent GPS stored | M3+M5 |
| Job/stop complete **409** when open cold excursion; dispatcher override | DR-CC-5 / D18 | M5 |
| Driver OSRM `/route` for in-app navigation (existing job/school route APIs may suffice) | DR-NAV-2 / D20 | M1 |
| Parent-safe calendar (`no_service` for linked students) | GR-CAL-1 | M3 |
| Install session `assignedUserId` / my-queue | IN-DAY-1 | M4 |
| Role `Installer` (or custom role seed) | D-border | M4 |
| Guided install photo slots in checklist schema | IN-PHO-1 | M4 |
| Driver excursion ack **or** documented call-only | DR-CC-3 | M5 |
| Follow-vehicle server optional | FM-MAP-8 can be client-only v1 | M2 |
| `I’m delayed` note → notify | DR-DAY-5 | M2 |
| Generalize `mobile_push_tokens.app_id` check | stop hardcoding school_* only if currently | M0 |

Do **not** invent a second job engine. Verticals stay on existing packages.

---

## 12. Repo / delivery

**Four standalone Expo repos** (not a monorepo):

| Repo | Store name | Header `X-Ostoul-App` | Bundle (proposed) |
|------|------------|------------------------|-------------------|
| `ostoul-manager` | Ostoul Fleet | `fleet-manager/1.x` | `ma.ostoul.fleet` |
| `ostoul-driver` | Ostoul Driver | `ostoul-driver/1.x` | `ma.ostoul.driver` |
| `ostoul-guardian` | Ostoul Guardian | `school-parent/1.x` | `ma.ostoul.guardian` |
| `ostoul-installer` | Ostoul Install | `ostoul-install/1.x` | `ma.ostoul.install` |

Each repo carries **full app docs** under `docs/` so it can be built without reading ostoul-web. Wire format still follows `ostoul-api/docs/openapi.yaml`. A shared TS SDK may be extracted later; v1 may duplicate auth/refresh clients.

| Topic | Choice |
|-------|--------|
| Maps | MapLibre (parity with web) |
| EAS | Expo Application Services; staging + prod flavors |
| Secrets | no API keys in app; JWT only |
| QA | Maestro smoke per repo |
| Seed | Atlas users + guardian magic-link |

ostoul-web PWA remains the fallback the week the stores reject a build.

---

## 13. Waves (no calendar estimates)

```text
M0  Platform     SDK, auth, push send, entitlements, design, app shells
M1  Driver core  My Day, jobs, DVIR, POD, SOS, driver-scoped map, in-app TBT, offline
M2  Fleet core   Now, map, alerts, jobs assign, tracking share, follow, immobilize
M3  Guardian     onboarding, SMS OTP, today, live, at-stop, push, quiet hours, share-link
M4  Installer    checklist, scan, stock, signals, report, offline  ✅ client 2026-08-27
M5  Driver verts school, waste, FS, cold, construction, rental lot
M6  Fleet verts  school ops, waste, cold, construction, rental yard, immobilize
M7  Polish       widgets LATER-gated, walk-around GPS, TTS, widgets skip if still LATER
```

**Parallelism:** M3 Guardian can start after M0 (APIs exist). M4 Installer after M0. M1 blocks M5. M2 blocks M6.

**Do not start M5 until M1 exit:** a driver with only `dispatch` must already love the app.

---

## 14. Explicitly OUT (unless you flip)

- Native customer tracking app (keep `/public/track/{token}`)
- Renter login / marketplace
- Taxi / ride-hail
- Video / ADAS
- HOS/ELD
- In-app chat / payments
- Manager offline **create job** queue
- Driver reorder stops
- Guardian seeing the full bus roster
- Immobilize from Driver or Installer
- Traffic-aware ETAs
- Splitting Fleet vs Driver vs Admin into more store listings

---

## 15. Creative ideas parked as LATER (not forgotten)

| ID | Idea | Why wait |
|----|------|----------|
| X-1 | Watch complication for Guardian ETA | platform tax |
| X-2 | NFC waste bins | hardware |
| X-3 | “Which bus is mine” camera heading AR | gimmick until GPS is trusted |
| X-4 | Dispatcher voice note on alert | storage + i18n |
| X-5 | Auto briefing of overnight exceptions | LLM later, not now |
| X-6 | Parent live GPS trail to the stop | privacy — D19 is **chip only** |
| X-7 | *(removed)* D18 block-POD-on-excursion is **IN** | |
| X-8 | Immobilizer test in Installer | safety |

---

## 16. Approval checklist

**Locked 2026-08-18:** D1–D20 · §6–§9 feature buckets as written (no ID flips).

- [x] D2, D8, D17–D20 locked  
- [x] Remaining feature IDs in §6–§9 accepted  
- [x] Status → **approved**  
- [x] M0 API gaps ticketed in ostoul-api (**MOBILE-M0-PUSH** in [features/mobile-push.md](features/mobile-push.md); GitHub issue create blocked from agent)
- [ ] Bundle IDs / Apple / Play accounts owned  
- [ ] FCM + APNs + Twilio OTP credentials in deploy  

**Next:** M0 app shells (SDK + four repos) after API push land; do not start M1 until shells exist.
