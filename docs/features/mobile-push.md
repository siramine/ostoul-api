# Feature: Mobile push (FCM / APNs)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-26 |
| **Updated** | 2026-08-26 |
| **Ticket** | MOBILE-M0-PUSH (GitHub create blocked from agent; track here + plan §11) |
| **Related** | [mobile-four-apps-implementation-plan.md](../mobile-four-apps-implementation-plan.md) D10 / SH-PUSH-1 / §11 M0 · [school-mobile-apps.md](school-mobile-apps.md) |

## Goal / problem statement

Four native apps need real device push. Today `mobile_push_tokens` only accepts school app ids and the worker send path is a no-op stub. Manager / Driver / Installer have no org register route.

## Scope

### In scope

- `app_id`: `fleet_manager` \| `ostoul_driver` \| `school_parent` \| `ostoul_install`
- Migrate legacy `school_driver` → `ostoul_driver`
- `subject_type`: `user` \| `driver_user` \| `guardian`
- Org routes `POST/DELETE /auth/me/push-tokens` (Manager / Driver / Installer)
- FCM HTTP v1 + APNs HTTP/2 sender; no-op when credentials unset (same honesty as VAPID)
- Wire school S4 push hooks to the real sender when configured

### Out of scope

- Full §10 push matrix for every vertical event (expand as waves land)
- Guardian SMS OTP, quiet-hours preference UX
- Expo Push service (clients register native FCM/APNs device tokens)

## Dependencies

- Domains: school mobile tokens, notifications worker
- External: Google FCM, Apple APNs
- Feature docs: school-mobile-apps.md

## API changes

| Method | Path | Auth | Notes |
|--------|------|------|-------|
| POST | `/auth/me/push-tokens` | Org JWT (`PermWrite` / `PermDriverWrite`) | Body: `platform`, `token`, `appId` (`fleet_manager` \| `ostoul_driver` \| `ostoul_install`) |
| DELETE | `/auth/me/push-tokens/{id}` | Org JWT | Subject-scoped |
| POST | `/school/driver/push-tokens` | Driver write | Now stores `app_id=ostoul_driver`, `subject_id` = org **user** id |
| POST | `/school/parent/push-tokens` | Parent JWT | Unchanged `school_parent` |

## Database changes

- Migration `000112_mobile_push_four_apps.sql`: expand CHECK on `app_id` + `subject_type`; rewrite `school_driver` → `ostoul_driver`

## Event changes

- None new. Existing school push hooks deliver via FCM/APNs when configured.

## UI changes

- Native apps only (not ostoul-web). Web Push remains VAPID.

## Edge cases

- Credentials unset → log + no-op (register still succeeds)
- API keys / platform JWTs cannot register mobile tokens
- Invalid / stale provider tokens: best-effort send; prune on hard 404/410 when identifiable
- Driver tokens: `subject_type=driver_user` + org user id so fan-out via `ListDriverUserIDs` matches

## Rollout plan

- Feature flag: none (env credentials gate send)
- Migration: expand enum then data rewrite
- Monitoring: worker debug/info on send counts + provider errors
- Rollback: re-tighten CHECK only after draining new app_ids (prefer forward fix)

## Open questions

- None for M0. Bundle IDs / FCM project ownership are ops (plan approval checklist).
