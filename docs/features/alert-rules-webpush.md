# Feature: Alert rules depth + Web Push (IPC W8)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-12 |
| **Updated** | 2026-08-12 |
| **Wave** | IPC W8 |
| **Related** | [notify-out](notify-out.md) · [device-integ](device-integ.md) · [fleet-reliability](fleet-reliability.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P8, D8) |

## Goal / problem statement

Alert rules today cover overspeed / idle / harsh / offline only. Geofence enter/exit always create alerts without consulting `alert_rules`. Battery / external-power signals exist on VCS (W6) but do not fire configurable alerts. Org web users have email/SMS prefs but no browser push channel.

## Locked decisions (D8 + W8)

| # | Decision |
|---|----------|
| **D8** | **Web Push (VAPID)** for ostoul-web org users. Not school FCM/APNs. Email/SMS remain. |
| Catalog | Allowed `ruleType` values (MVP): existing four + `geofence_enter`, `geofence_exit`, `battery_low`, `ext_power_lost`, and `fuel_sudden_drop` (eval wired in W7). |
| Geofence unify | `handleGeofence` creates an alert **only** when an active rule of matching type exists for the tenant. No rule → no alert row (webhooks for raw geofence events may still enqueue from the geofence producer; alerts worker stops always-on alert creation). |
| Thresholds | `battery_low`: threshold = battery % (fire when `battery_pct` ≤ threshold). `overspeed` / `idle_timeout` / `harsh_braking` unchanged. `geofence_*` / `offline` / `ext_power_lost`: threshold ignored (0 OK). `fuel_sudden_drop`: % drop within lookback (default 15). |
| Eval source | `battery_low` / `ext_power_lost` evaluated on `position.received` using payload attrs and/or VCS columns already written by ingest (same aliases as W6). Dedupe per rule+vehicle+hour (same pattern as overspeed). |
| Push prefs | Additive `users.notify_webpush` (default false, opt-in) + `notificationPrefs.webpush` / `providers.webpush` on `GET /auth/me`. |
| VAPID unset | Sender no-op (same honesty pattern as email); prefs and subscriptions still persist; fan-out stays in_app (+ email when configured). |
| Subscriptions | One row per browser endpoint; upsert on register; DELETE by endpoint (body) or all for user. Gone/410 endpoints pruned on send. |

## Scope

### In scope

- Feature doc (this file)
- Alert rule type validation matrix on create/update
- Alerts worker: geofence gated by rules; `battery_low` + `ext_power_lost` evaluators; `fuel_sudden_drop` eval in W7
- Migration `web_push_subscriptions` + `users.notify_webpush`
- `POST /auth/me/web-push`, `DELETE /auth/me/web-push`
- Extend `PATCH /auth/me/notification-prefs` with `webpush`
- Notifications: channel `webpush`, VAPID sender, FanOut honors prefs + subscriptions
- Web: rule form options aligned to API types; Settings push subscribe / unsubscribe UX; en/fr/ar
- Tests + OpenAPI + `docs/api/implemented.md`; mark W8 done in closure plan

### Out of scope

- W4 driver scoring, W7 fuel probe ingest/eval, W9 PWA service worker / offline queue, W11 OTel
- School FCM/APNs / parent push
- Org-level default prefs, digests, HTML push templates
- Per-geofence rule targeting (all active geofences share type rules)
- Changing entitlement packaging (`alerts` already enforced)

## Rule catalog

| `ruleType` | Trigger | Threshold meaning | Worker in W8 |
|------------|---------|-------------------|--------------|
| `overspeed` | position speed | km/h limit | yes (existing) |
| `idle_timeout` | low speed dwell | minutes | yes (existing) |
| `harsh_braking` | speed delta | km/h drop | yes (existing) |
| `offline` | `device.offline` | ignored | yes (existing) |
| `geofence_enter` | `geofence.entered` | ignored | yes (unify) |
| `geofence_exit` | `geofence.exited` | ignored | yes (unify) |
| `battery_low` | position / VCS `battery_pct` | % floor | yes |
| `ext_power_lost` | position / VCS `ext_power` false | ignored | yes |
| `fuel_sudden_drop` | position fuel % drop | % drop window | **yes (W7)** |

Web form legacy aliases (`geofence`, `idle`, `harsh`) map to `geofence_enter` / `idle_timeout` / `harsh_braking` (or replace options entirely with canonical types). Prefer **canonical API names** in the form.

### Geofence behavior change (honesty)

Today every enter/exit creates an alert. After W8: operators must enable `geofence_enter` / `geofence_exit` rules (or keep existing always-on behavior only if we seed — **locked: no auto-seed**; document migration note that tenants who relied on always-on geofence alerts need to create rules). Seed/demo tenant may get sample rules in bootstrap if already seeding overspeed.

## API

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| POST | `/alert-rules` | Write + `alerts` | Reject unknown `ruleType` with 400 |
| PATCH | `/alert-rules/{id}` | Write + `alerts` | Same validation |
| GET | `/auth/me` | Bearer | `notificationPrefs.webpush`, `providers.webpush`, optional `vapidPublicKey` when configured |
| PATCH | `/auth/me/notification-prefs` | Bearer | Body may include `webpush: bool` |
| POST | `/auth/me/web-push` | Bearer | Register/upsert subscription |
| DELETE | `/auth/me/web-push` | Bearer | Unregister by `endpoint` (body) |

### POST `/auth/me/web-push` body

```json
{
  "endpoint": "https://…",
  "keys": { "p256dh": "…", "auth": "…" },
  "userAgent": "optional"
}
```

### DELETE `/auth/me/web-push` body

```json
{ "endpoint": "https://…" }
```

Omit `endpoint` → delete all subscriptions for the current user (logout / “disable push” convenience).

### `GET /auth/me` additive fields

| Field | Type | Notes |
|-------|------|-------|
| `notificationPrefs.webpush` | bool | From `users.notify_webpush` |
| `providers.webpush` | bool | VAPID configured on this process |
| `vapidPublicKey` | string? | Present only when `providers.webpush`; used by `PushManager.subscribe` |

## Database

Migration `000076_alert_rules_webpush.sql` (next number after `000075`):

```sql
ALTER TABLE users
  ADD COLUMN IF NOT EXISTS notify_webpush BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS web_push_subscriptions (
  id           TEXT PRIMARY KEY,
  tenant_id    TEXT NOT NULL REFERENCES tenants(id),
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  endpoint     TEXT NOT NULL,
  p256dh       TEXT NOT NULL,
  auth         TEXT NOT NULL,
  user_agent   TEXT,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (endpoint)
);

CREATE INDEX IF NOT EXISTS web_push_subscriptions_user_idx
  ON web_push_subscriptions (tenant_id, user_id);
```

No schema change to `alert_rules` (types are string-validated in app).

## Config

```
OSTOUL_VAPID_PUBLIC_KEY=
OSTOUL_VAPID_PRIVATE_KEY=
OSTOUL_VAPID_SUBJECT=mailto:ops@ostoul.com
```

Configured when public + private key set. Subject defaults to a mailto contact if unset but keys present.

## Notifications fan-out

1. Always insert `in_app` (existing).
2. Email when `notify_email` + SMTP (existing).
3. **New:** for each target with `notify_webpush`, load that user’s `web_push_subscriptions` and send via VAPID Web Push; if sender nil / VAPID unset → skip (no error). Persist optional delivery row only if existing notifications table supports channel — prefer send without requiring a second in-app row; may record `channel=webpush` notification row for audit consistency with email path (match email: best-effort send, no hard fail of fan-out).

Channel constant: `webpush`.

## Web (ostoul-web)

- Alert rule create/edit: options = canonical MVP types including `fuel_sudden_drop`.
- Settings: Web Push toggle — when `providers.webpush`, request Notification permission, `pushManager.subscribe` with `vapidPublicKey`, POST subscription; unsubscribe → DELETE. When provider unset, show stored-pref hint like email/SMTP.
- i18n: en / fr / ar for rule labels + push copy.

## Events

No new event types. Geofence-gated alerts still publish `alert.created` when a rule matches (today geofence path often skips `alert.created` — **align to publish `alert.created`** when an alert row is created so notifications worker fans out). Update [events.md](../events.md) note if payload gains `ruleId`.

## Tests

- Rule type matrix: accept MVP set; reject unknown.
- Geofence: no active rule → no alert; with rule → alert + `alert.created`.
- `battery_low` / `ext_power_lost`: fire once under threshold / power lost; dedupe.
- Web Push: FanOut mocked sender called when pref + subscription + VAPID; no-op when VAPID unset.
- HTTP register/delete subscription + prefs round-trip.

## Exit criteria

- New rule types creatable via API/UI; unknown types 400.
- Enabled `geofence_enter`/`exit` rules produce alerts; without rules, no geofence alert spam.
- `battery_low` / `ext_power_lost` create alerts from position/VCS signals.
- `fuel_sudden_drop` evaluated in W7 (probe attrs → alert + `fuel.probe.drop`).
- User with webpush pref + subscription receives push on overspeed when VAPID set; unset VAPID → in_app/email only.
- OpenAPI + `implemented.md` updated; W8 marked **done** in closure plan tracking.

## Approval note

Scope above matches IPC W8 steps 1–7. Implement after this doc is accepted as the PR contract.
