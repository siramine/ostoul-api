# Feature: OTA Real (I12)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Iteration** | I12 |
| **Related ADRs** | [0010-ota-traccar-custom-channel](../adr/0010-ota-traccar-custom-channel.md) |

## Goal / problem statement

OTA campaigns flipped status and optionally queued Traccar commands, but per-device rows never progressed from real command feedback. Operators need pending → sent → succeeded|failed with campaign progress aggregates.

## Scope

### In scope

- Traccar `custom` firmware commands as the v1 channel (ADR-0010)
- Persist Traccar `command_id` on `ota_campaign_devices`
- Pause / cancel semantics (stop enqueue; cancel remaining non-terminal)
- Ack via `commandResult` webhook, position firmware hints, and stale timeout
- Recompute campaign `progress` / `success` / `failed`; terminal campaign status
- OpenAPI retag OTA lifecycle → `implemented`
- Web: honest device table copy; disable Start when plan lacks `ota`

### Out of scope

- Native per-protocol firmware OTA APIs
- Recalling in-flight device flashes
- Push notification of campaign completion (Deferred)

## Dependencies

- Domains: catalog (OTA), devices (CommandPort), traccar (commands + webhook)
- External: Traccar with API token for push; webhook enabled for commandResult / positions
- Feature docs: [admin-real](admin-real.md) (device rows), [device-integ](device-integ.md) (commands)

## API changes

- `POST /ota/campaigns/{id}/start|resume|retry-failed` — enqueue pending/failed → `sent` or `failed`; persist command id
- `POST …/pause` — status `paused`; no further enqueue
- `POST …/cancel` — status `cancelled`; remaining non-terminal → `cancelled`
- `GET …/devices` — states include `pending|sent|succeeded|failed|cancelled` (legacy `updating`/`success` accepted as aliases)

## Database changes

- `migrations/000026_ota_real_i12.sql` — `ota_campaign_devices.command_id`, `sent_at`, `terminal_at`

## Config

```
OSTOUL_OTA_ACK_TIMEOUT=24h
```

## UI changes

- OtaDetailView: remove “firmware push remains stub” empty hint
- Start disabled + toast when subscription lacks `ota` entitlement
- Toasts no longer claim stub on start/resume/retry

## Edge cases

- Traccar token unset: push marks devices `failed` with unavailable message (campaign still `running`)
- Unmapped device: Configure fails → device `failed`
- Pause then resume: only `pending`/`failed` rows are pushed again (`sent` left alone)
- Timeout: `sent` older than ack timeout → `failed` “ack timeout”
