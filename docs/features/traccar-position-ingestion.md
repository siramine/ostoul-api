# Feature: Traccar Position Ingestion Bridge

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-08-07 |
| **Related ADRs** | ADR-0001, ADR-0002 |

## Goal / problem statement

Devices speak many protocols. Ostoul needs reliable positions without owning protocol code. Traccar should decode and forward; Ostoul should normalize, store, and fan out events.

## Scope

### In scope

- Webhook ingress on **ingest-http** `POST /internal/traccar/webhook` (not public API)
- Device ID mapping (+ `vehicleId` join from `devices`)
- Normalization to `telemetry.Position`
- Publish `position.received`, `device.online`, `device.offline`
- Compose Traccar **position** (and **event**) JSON forward into Ostoul
- Optional seed sync of real Traccar device IDs when `OSTOUL_TRACCAR_API_TOKEN` is set

### Out of scope

- Traccar UI
- Complex alert rule DSL (overspeed worker is separate)
- Primary ingest via polling `GET /api/positions` (backfill only — see I15 `OSTOUL_TRACCAR_BACKFILL_INTERVAL`)

## Dependencies

- Domains: devices, telemetry, ingestion, eventbus, traccar
- External systems: Traccar, Postgres, Kafka
- Feature docs: [position-domain-workers.md](position-domain-workers.md)

## Ingest path

```
Device → Traccar → POST JSON forward → ingest-http:8083/internal/traccar/webhook
       → (Kafka ostoul.positions.raw when configured) → Bridge (map + normalize)
       → positions + outbox → Kafka workers
       → GET /api/v1/vehicles/positions | SSE /stream/positions
```

### Accepted webhook shapes

1. **Modern Traccar PositionData** (compose default): `{ "position": {…}, "device"?: {…} }`
2. **Legacy flat Position** at root (`deviceId` + `latitude`)
3. **Ostoul curl fixture**: `{ "event": "position", "position": {…} }` (`event` string ignored when `position` present)
4. **Traccar EventData** for presence: `{ "event": { "type": "deviceOnline"|"deviceOffline", "deviceId", "serverTime" }, … }`
5. **Ostoul slim presence**: `{ "device": { "deviceId", "status": "online"|"offline", "eventTime" } }`

Timestamps accept RFC3339 and Traccar’s `+0000` zone.

### Auth / flag

- Header `X-Ostoul-Webhook-Secret` must match `OSTOUL_TRACCAR_WEBHOOK_SECRET` (always required; empty/missing/wrong → **401**)
- Outside `OSTOUL_ENV=development`, empty or `dev-webhook-secret` fail process config load when Traccar is enabled
- Ingress is **`cmd/ingest-http` only** (`POST /internal/traccar/webhook`); the public API does not mount this route
- `OSTOUL_TRACCAR_ENABLED=false` → `503 unavailable` (compose sets `true`)

## Compose forward

`deploy/docker/docker-compose.yml` sets Traccar env overrides:

- `FORWARD_TYPE=json`
- `FORWARD_URL=http://ingest-http:8083/internal/traccar/webhook`
- `FORWARD_HEADER=X-Ostoul-Webhook-Secret: dev-webhook-secret`
- `FORWARD_RETRY_ENABLE=true` with delay/count/limit sized for ~100 pos/s bursts
- matching `EVENT_FORWARD_*` for online/offline

Reference XML (non-env deploys): `deploy/docker/traccar.xml`.

Primary scale path: webhook → Kafka `ostoul.positions.raw` → parallel Bridge consumers in `cmd/ingest-http` (see [scale-500.md](scale-500.md)).

## Device mappings

`POST /devices` (Provision) creates the Ostoul device, calls Traccar `EnsureDevice` via `CommandPort`, and upserts `device_mappings`. On Traccar failure the device is marked `failed` (no silent mapping gap). Traccar IDs stay off the public API; clients see `mapped: true|false`.

Seed no longer inserts placeholder Traccar IDs. When `OSTOUL_TRACCAR_API_TOKEN` is set, `make seed` / simulate use the same `DeviceService.EnsureMapping` path as Provision — required for OsmAnd/protocol → Traccar → Ostoul.

## API changes

- Internal webhook only (not public product API)

## Database changes

- `device_mappings`, `positions` (+ outbox) tables
- `traccar_webhook_audit`

## Event changes

- Produced: `position.received`, `device.online`, `device.offline`
- Consumed: Kafka workers handle `position.received` (trip / geofence / overspeed)

## UI changes

- Live map consumes Ostoul position APIs (not Traccar)

## Smoke

Requires API up, DB seeded, webhook enabled:

```bash
make seed
make smoke-traccar
```

Asserts a Traccar-shaped POST for `deviceId=1001` appears on `GET /api/v1/vehicles/positions` with `vehicleId=seed_veh_1`.

## Live fleet simulator

`cmd/simulate` drives all `seed_*` devices every few seconds via **OsmAnd → Traccar** (port `:5055`) — the same protocol path as real OBD trackers. Traccar forwards positions to Ostoul through its configured webhook. There is no direct webhook bypass.

```bash
make seed              # 50 vehicles + drivers + related data
make simulate          # OsmAnd → Traccar for the seeded fleet
# or
make seed-heavy        # 500 vehicles
make simulate-heavy    # concurrent OsmAnd ticks (5s interval)
# or
make compose-sim       # docker profile "sim"
```

Requires `OSTOUL_TRACCAR_API_TOKEN` so seed/simulate can register devices in Traccar (`EnsureMapping`). Env: `OSTOUL_SIM_INTERVAL`, `OSTOUL_SIM_OSMAND_URL`, `OSTOUL_SIM_WORKERS` (heavy), `OSTOUL_SIM_HEAVY=1`.

Optional **road-follow** on Morocco OSM: place extract at `data/osm/morocco-260813.osm.pbf`, then:

```bash
make osrm-build   # Docker extract/partition/customize (slow, multi-GB)
make osrm-up      # OSRM on :50000 (host; avoids Traccar :5000–5150)
# Shared client: OSTOUL_OSRM_URL (API/worker) or OSTOUL_SIM_OSRM_URL (sim; falls back to OSTOUL_OSRM_URL)
OSTOUL_OSRM_URL=http://localhost:50000 make simulate
# compose: OSTOUL_OSRM_URL=http://osrm:5000 make compose-sim  (with --profile osrm / make compose-osrm)
```

Without `OSTOUL_SIM_OSRM_URL` / `OSTOUL_OSRM_URL`, motion stays synthetic (bearing walk). Soft routing status appears on API `GET /ready` (`routing.configured` / `routing.healthy`) and never fails readiness.

## Position backfill (I15)

Optional gap fill when webhooks miss ticks: set `OSTOUL_TRACCAR_BACKFILL_INTERVAL` (e.g. `60s`) with `OSTOUL_TRACCAR_API_TOKEN`. The API polls Traccar `GET /api/positions` and feeds the Bridge (idempotent `traccar:{deviceId}:{positionId}`; unmapped devices skipped).

## Edge cases

- Unknown Traccar device ID → not found
- Duplicate position deliveries (idempotency key `traccar:{deviceId}:{positionId}`)
- Invalid / zero fix (still stored; filters may apply later)

## Rollout plan

- Feature flag: `OSTOUL_TRACCAR_ENABLED`
- Start in staging with webhook secret
- Rollback: disable webhook / flag

## Decisions

- Prefer **Traccar JSON position forward → Ostoul webhook** over Kafka-from-Traccar or REST polling for primary ingest.
