# AdminReal (I5)

Integration surfaces stop being no-ops: outbound webhook HTTP delivery, API-key machine auth, export download, and OTA device lists. Firmware **ack lifecycle** landed in I12 — see [ota-real](ota-real.md).

## API

- `GET /webhooks/{id}/deliveries` — recent delivery attempts (`pending` / `success` / `failed`)
- Background poller POSTs `webhook_deliveries` rows to `webhooks.endpoint` (retries on 5xx / network, max 5)
- `X-Api-Key: ost_…` (or Bearer) authenticates via SHA-256 `secret_hash` on `api_keys`
- `POST /exports` → `export_jobs`; poller renders CSV/JSON; `GET /exports/{id}/download` streams bytes
- `GET /ota/campaigns/{id}/devices` — per-device rows seeded on create/start
- OTA lifecycle (I12): start/resume/retry push Traccar `custom` firmware commands; pause/cancel stop enqueue;
  ack via `commandResult` webhook, position firmware hints, or `OSTOUL_OTA_ACK_TIMEOUT`

## Workers / jobs

- Webhook delivery + export pollers run inside `ostoul-api` (Postgres `SKIP LOCKED`, not Kafka)
- OTA ack timeout worker (I12) fails stale `sent` rows

## Web

- Export: create → poll status → trigger browser download
- OTA detail: load device list with live per-device status
- Webhooks: deliveries visible from list row expand / client method
- API keys: `id` on type for rotate/revoke

## Migration

`000009_admin_real_i5.sql` — `api_keys.secret_hash`, delivery `http_status`/`last_error`, `export_jobs`, `ota_campaign_devices`
