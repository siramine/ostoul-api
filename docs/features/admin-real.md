# AdminReal (I5)

Integration surfaces stop being no-ops: outbound webhook HTTP delivery, API-key machine auth, export download, and honest OTA device lists (firmware **ack** remains stub through I12).

## API

- `GET /webhooks/{id}/deliveries` — recent delivery attempts (`pending` / `success` / `failed`)
- Background poller POSTs `webhook_deliveries` rows to `webhooks.endpoint` (retries on 5xx / network, max 5)
- `X-Api-Key: ost_…` (or Bearer) authenticates via SHA-256 `secret_hash` on `api_keys`
- `POST /exports` → `export_jobs`; poller renders CSV/JSON; `GET /exports/{id}/download` streams bytes
- `GET /ota/campaigns/{id}/devices` — per-device rows seeded on create/start
- OTA `start|pause|resume|cancel|retry-failed` remain **stub** for firmware lifecycle:
  - Catalog flips campaign/device status
  - HTTP handler also best-effort Traccar `custom` firmware commands on start/resume/retry when token set (`phase4.pushOtaFirmware`)
  - No device ack → progress/completion protocol (I12)

## Workers / jobs

- Webhook delivery + export pollers run inside `ostoul-api` (Postgres `SKIP LOCKED`, not Kafka)

## Web

- Export: create → poll status → trigger browser download
- OTA detail: load device list; UI may still say push is stub until I12 ack lands
- Webhooks: deliveries visible from list row expand / client method
- API keys: `id` on type for rotate/revoke

## Migration

`000009_admin_real_i5.sql` — `api_keys.secret_hash`, delivery `http_status`/`last_error`, `export_jobs`, `ota_campaign_devices`
