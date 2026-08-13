# Feature: Manager / Driver PWA offline (IPC W9)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-13 |
| **Wave** | IPC W9 |
| **Related** | [alert-rules-webpush](alert-rules-webpush.md) · [dvir-checklists](dvir-checklists.md) · [dispatch-jobs](dispatch-jobs.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P9, D8, D9, Q5) |

## Goal / problem statement

Manager and Driver “mobile” today is a responsive SPA only: no install prompt, no offline shell, and Driver job/DVIR mutations fail when the network drops. Ops need an installable PWA with a cached shell, an honest offline banner, and an idempotent Driver mutation queue that syncs when connectivity returns — without shipping separate native apps or school FCM/APNs.

## Locked decisions (D9 + D8 + Q5)

| # | Decision |
|---|----------|
| **D9** | **Single ostoul-web app**; role-aware offline queues for **Driver** job/DVIR mutations only in MVP (**not** Dispatcher create). |
| **D8** | Reuse **Web Push (VAPID)** from W8 — in-app permission prompt only; no school FCM/APNs. |
| **Q5** | **Driver-only** offline mutation queue (DVIR submit + job status updates). **Manager install is read-mostly** (shell + cached last session UI; no Manager write queue). |
| Library | **`vite-plugin-pwa`** (Workbox) — standard Vite path; production build emits SW + manifest. |
| Queue storage | **IndexedDB** (not memory-only) so queued mutations survive tab close / relaunch. |
| Idempotency | Client-generated **`Idempotency-Key` header** on Driver DVIR + job status mutations; server dedupe via existing `IdempotencyClaimer` / `processed_events` (same pattern as job status + POD). |
| Queued mutations | **Only** `POST /jobs/{id}/status` and `POST /dvir`. |
| Conflict policy | **Server wins** + toast: business 4xx/409 (invalid transition, access, validation) → drop/mark failed + toast; **idempotency 409** → treat as **already synced (success)**; network errors → keep queued. |
| Background sync | **Best-effort** (`sync` / online event / app resume). No guarantee when browser lacks Background Sync. |
| Push SW | Fold W8 `public/push-sw.js` push handlers into the PWA service worker (one registration); Settings + optional post-login prompt when `providers.webpush` / `vapidPublicKey` present. |
| VAPID unset | Same honesty as W8: prompt/subscribe path no-ops / hidden when provider false; prefs still persist. |

## Scope

### In scope

- Feature doc (this file) — approve before large code
- Vite PWA: service worker, web manifest, icons (192/512); production build emits SW
- Offline shell: precache app shell + last localization pack (en/fr/ar bundles already in build); offline banner in app shell
- Driver mutation queue (IndexedDB): DVIR submit + job status; flush on online / visibility / best-effort Background Sync
- API: ensure `Idempotency-Key` on `POST /dvir` (job status already claims); document header on both; web client always sends key for these mutations (online and queued)
- Web Push permission prompt in-app (ties to W8 `/auth/me/web-push` + VAPID)
- Tests (web queue/idempotency client; API DVIR idempotency); OpenAPI + `docs/api/implemented.md`; mark W9 done in closure plan
- en/fr/ar for offline banner, sync toasts, install/push copy

### Out of scope

- Separate native apps (Android/iOS)
- Dispatcher / Manager offline **write** queues (job create, assign, catalog CRUD)
- School parent/driver native / FCM / APNs
- Offline map tiles / MapLibre tile cache
- Full offline catalog CRUD or live position stream offline
- Guaranteed Background Sync on all browsers
- Changing entitlement packaging
- W11 OTel; reopening done waves

## Dependencies

- Domains: dispatch (jobs, DVIR), auth/me (web-push, notification prefs), existing HTTP idempotency store
- External: browser Service Worker, PushManager, optional Background Sync
- Feature docs: W8 Web Push must remain the push channel (already done)

## API changes

No new routes. Additive contract honesty + DVIR idempotency parity.

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| POST | `/jobs/{jobId}/status` | Driver write + `dispatch` | **Existing:** optional `Idempotency-Key` → claim `http:job-status`; duplicate → **409** idempotency conflict. W9 web **always** sends a key. |
| POST | `/dvir` | Driver write + `dispatch` | **Add:** same `Idempotency-Key` claim (`http:dvir`); duplicate → **409**. OpenAPI documents header. |

### Idempotency semantics (locked)

1. Header name: `Idempotency-Key` (UUID or opaque client string, max length per existing claimer / outbox conventions).
2. Missing key: **allowed** for backward compat (API clients / scripts); ostoul-web Driver paths **must** send one.
3. First successful claim processes the mutation.
4. Replay of the **same** key → **409** `idempotency_conflict` (existing `claimHTTPIdempotency`). Offline flusher treats this as **success** (already applied).
5. Different key + conflicting business state (e.g. job already `completed`) → normal domain error → queue item fails; toast “server wins”.

### Migrations

**None expected.** Reuse `processed_events` via `IdempotencyClaimer`. Add a migration only if claimer scoping or TTL needs a new table (not planned for MVP).

## Event changes

**None.** Job status and DVIR already produce existing events; W9 does not introduce a first producer of a new event type. Do not touch `events.md` unless implementation accidentally adds one (then update in the same PR).

## Web / PWA

### Build

- Add `vite-plugin-pwa` to ostoul-web.
- Manifest: name/short_name Ostoul, `display: standalone`, theme/background aligned to existing shell, `start_url: /`, icons 192 + 512 (PNG under `public/` or generated assets).
- Workbox: precache build assets (JS/CSS/HTML/i18n chunks); runtime caching for same-origin static only — **do not** cache authenticated API JSON as source of truth.
- Register SW from app entry (dev: optional / document; prod: required for install).
- Replace standalone `/push-sw.js` registration with the PWA SW that still handles `push` + `notificationclick` (migrate W8 handlers).

### Offline UX

- Detect `navigator.onLine` + `online`/`offline` events; show persistent **offline banner** (shell).
- When offline, Driver DVIR / job status actions enqueue instead of failing hard; optimistic local UI optional but not required for MVP — minimum: toast “Queued; will sync when online”.
- On flush success: toast synced; on server-wins failure: toast with reason; queue row removed or marked failed (failed visible briefly / dismissible).
- Manager: install + offline shell + banner; writes that are not Driver queue types still fail online-only (existing behavior).

### Mutation queue (IndexedDB)

Suggested store shape (implementation may use `idb` or thin wrapper):

| Field | Notes |
|-------|-------|
| `id` | Local UUID |
| `idempotencyKey` | Same value sent as header |
| `method` / `path` / `body` | Replay payload |
| `createdAt` | Ordering |
| `status` | `pending` \| `syncing` \| `failed` |
| `lastError` | Optional |

Flush: serial or small concurrency; stop on auth failure (refresh already handled by W1 interceptor; if refresh fails → logout, leave queue for next session).

### Web Push prompt

- When logged in, `providers.webpush === true`, and Notification permission is `default`: optional non-blocking in-app prompt (Settings remains source of truth from W8).
- Do not spam every navigation; once dismissed per session (or localStorage flag) is enough for MVP.
- When VAPID unset: no prompt; Settings honesty copy unchanged.

## Edge cases

- Tab closed mid-sync: IndexedDB retains `pending`; next launch flushes.
- Multiple tabs: single-flight lock (BroadcastChannel or IDB flag) to avoid double flush races; server idempotency is the backstop.
- Stale job: Driver queues `in_progress` → Dispatcher already completed → sync 4xx → toast, drop item.
- Install on iOS Safari: limited SW/push; document best-effort; Android Chrome is the exit-criteria target.
- Dev without SW: queue still works online-path with keys; offline shell may be prod-only — document.

## Rollout

- Feature flag: none required; PWA assets ship with web build.
- Rollback: revert web SW registration / remove plugin; API DVIR idempotency is additive and safe to leave.
- Monitoring: client toasts only in MVP; optional later metric on sync failures.

## Exit criteria

- Installable on **Android Chrome** (manifest + SW).
- Driver can complete a **queued** job status / DVIR mutation offline and sync when online (**idempotent**).
- Manager install works **read-mostly**.
- Offline banner when disconnected; shell still loads from cache.
- Web Push prompt available when VAPID configured; no-op / hidden when unset (W8 honesty).

## Open questions (resolved for this wave)

| Q | Resolution |
|---|------------|
| Driver-only vs Dispatcher create queue | **Driver-only** (Q5 / D9). |
| Library | **vite-plugin-pwa**. |
| Queue storage | **IndexedDB**. |
| Idempotency shape | **`Idempotency-Key` header**; 409 replay = client success. |

Approve this doc (or note deltas) before implementation PR `ipc/w9-pwa`.

## Implementation notes (done)

- API: `POST /dvir` claims `Idempotency-Key` via `http:dvir` (parity with job status).
- Web: `vite-plugin-pwa` injectManifest (`src/sw.ts`) with push handlers; IndexedDB queue; offline banner; Driver `setJobStatusQueued` / `submitDVIRQueued`; in-app push prompt when VAPID configured.
- Tests: `dvir_idempotency_test.go`, `src/lib/offline/queue.test.ts`.
- Precache allows up to 4 MiB for the large app chunk (`injectManifest.maximumFileSizeToCacheInBytes`).
