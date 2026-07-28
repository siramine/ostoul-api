# API Request / Response Examples

## Health

`GET /api/v1/health`

```json
{ "status": "ok", "service": "ostoul-api", "time": "2026-07-26T01:00:00Z" }
```

## Create fleet

`POST /api/v1/fleets`

```http
Authorization: Bearer dev
X-Org-Id: org_atlas
Content-Type: application/json

{ "name": "Casablanca North", "region": "MA-CAS" }
```

```json
{
  "id": "flt_…",
  "tenantId": "org_atlas",
  "name": "Casablanca North",
  "region": "MA-CAS"
}
```

## Create vehicle

```json
{ "fleetId": "flt_…", "plate": "12345-A-6", "model": "Actros 1845" }
```

## Provision device

```json
{ "imei": "356938035643809", "serial": "OST-8821", "model": "OST-T400" }
```

## Acknowledge alert

`POST /api/v1/alerts/{id}/acknowledge` → alert with `status: acknowledged`.

## Traccar webhook (internal)

Modern Traccar position forward (`PositionData`) and the Ostoul curl fixture both use a nested `position` object:

```json
{
  "event": "position",
  "position": {
    "id": 1001,
    "deviceId": 42,
    "latitude": 33.5731,
    "longitude": -7.5898,
    "speed": 34.5,
    "course": 120,
    "fixTime": "2026-07-26T01:00:00Z",
    "attributes": { "ignition": true }
  }
}
```

Header: `X-Ostoul-Webhook-Secret: <secret>`

Requires `OSTOUL_TRACCAR_ENABLED=true`. Smoke: `make smoke-traccar`.
