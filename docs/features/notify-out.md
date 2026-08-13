# Feature: Notify Out (I11)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Iteration** | I11 |

## Goal / problem statement

In-app notification fan-out already works; outbound email/SMS stayed noop/`recorded`. Ops need real email for subscribed users and honest SMS delivery status for driver messages.

## Scope

### In scope

- SMTP email sender (`OSTOUL_EMAIL_*`); unset → Noop (in-app only)
- Twilio SMS sender (`OSTOUL_SMS_*`); unset → SMS attempts persist as `failed` with explicit error
- Notification worker: in-app fan-out **and** email when user `notify_email` is on and SMTP is configured
- Per-user prefs: `notify_email`, `notify_sms` on `users`
- `GET /auth/me` returns prefs + provider capability flags; `PATCH /auth/me/notification-prefs`
- Web: settings email toggle; SMS channel only when SMS provider configured; toast copy reflects `sent`/`failed`

### Out of scope

- Push (FCM/APNs) — Deferred (not in I15 subset). Org Web Push (VAPID) is IPC W8 — see [alert-rules-webpush](alert-rules-webpush.md).
- Org-level default prefs / digests
- HTML email templates

## Provider choice

| Channel | Provider | Why |
|---------|----------|-----|
| Email | **SMTP** (`net/smtp`) | No vendor lock-in; works with Resend/Postmark/SES SMTP relays and local Mailhog |
| SMS | **Twilio** REST | Common ops default; optional behind env |

## Dependencies

- Domains: notifications, catalog (driver messages), auth
- External: SMTP relay and/or Twilio when configured

## API changes

- `GET /auth/me` — adds `notificationPrefs` `{ email, sms }` and `providers` `{ email, sms }`
- `PATCH /auth/me/notification-prefs` — body `{ "email": bool, "sms": bool }`
- Driver message create: `channel=sms` → status `sent` or `failed` (never silent `recorded`)

## Database changes

- `migrations/000025_notify_out_i11.sql` — `users.notify_email`, `users.notify_sms` (default false / opt-in)

## Config

```
OSTOUL_EMAIL_SMTP_HOST=
OSTOUL_EMAIL_SMTP_PORT=587
OSTOUL_EMAIL_SMTP_USER=
OSTOUL_EMAIL_SMTP_PASSWORD=
OSTOUL_EMAIL_FROM=
OSTOUL_SMS_TWILIO_ACCOUNT_SID=
OSTOUL_SMS_TWILIO_AUTH_TOKEN=
OSTOUL_SMS_FROM=
```

Email configured when `HOST` + `FROM` set. SMS configured when Account SID + Auth Token + From set.

## UI changes

- Settings: Email notifications on/off
- Message driver: SMS option enabled only when `providers.sms`
- Toasts: SMS success/fail from response status

## Edge cases

- SMTP unset: prefs can still be stored; no outbound email
- SMS unset + `channel=sms`: row persisted with `status=failed`
- Driver with empty phone: `failed`
- Fan-out users without linked `users` row: in-app only
