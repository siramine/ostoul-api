# API Contract Overview

Canonical machine-readable contract: [`../openapi.yaml`](../openapi.yaml) (full UI sketch).

This folder documents the **scaffolded** Go routes that exist today and shared conventions.

## Conventions

### Versioning

All product routes: `/api/v1/...`

### Auth (placeholder)

```
Authorization: Bearer <token>
X-Org-Id: <tenantId>   # optional override when permitted
```

Stub authenticator accepts any non-empty bearer token.

### Pagination

```
GET /api/v1/vehicles?page=1&pageSize=50&q=casa&sort=-updatedAt
```

Response envelope:

```json
{
  "items": [],
  "total": 0,
  "page": 1,
  "pageSize": 50
}
```

### Errors

```json
{
  "error": {
    "code": "validation_failed",
    "message": "validation failed",
    "retryable": false,
    "details": [{ "field": "plate", "issue": "required" }]
  }
}
```

| HTTP | Code examples |
|------|----------------|
| 401 | `unauthorized` |
| 404 | `not_found` |
| 422 | `validation_failed` |
| 409 | `conflict`, `idempotency_conflict` |
| 503 | `unavailable` |
| 500 | `internal` |

### Filter / sort

- `q` — substring search
- resource-specific filters (`status`, `groupId`, …) per OpenAPI
- `sort` — field name; prefix `-` for descending

## Scaffolded endpoints

See [`implemented.md`](implemented.md) for the live Go surface.

| Method | Path | Summary |
|--------|------|---------|
| GET | `/health`, `/api/v1/health` | Liveness |
| POST | `/api/v1/auth/login` | JWT login |
| GET | `/api/v1/auth/me` | Current principal |
| POST | `/api/v1/auth/logout` | Client discard |
| GET | `/api/v1/overview/stats` | Dashboard KPIs |
| GET | `/api/v1/vehicles/positions` | Latest positions |
| GET/POST | `/api/v1/fleets` | List / create fleets |
| GET | `/api/v1/fleets/{id}` | Get fleet |
| GET/POST | `/api/v1/vehicles` | List / create vehicles |
| GET | `/api/v1/vehicles/{id}` | Get vehicle |
| GET/POST | `/api/v1/devices` | List / provision |
| GET | `/api/v1/devices/{id}` | Get device |
| GET | `/api/v1/alerts` | List alerts |
| GET | `/api/v1/alerts/{id}` | Get alert |
| POST | `/api/v1/alerts/{id}/acknowledge` | Acknowledge |
| POST | `/api/v1/alerts/{id}/resolve` | Resolve |
| GET | `/api/v1/trips` | List trips |
| GET | `/api/v1/trips/{id}` | Get trip |
| GET/POST | `/api/v1/geofences` | List / create |
| GET | `/api/v1/geofences/{id}` | Get geofence |
| PATCH | `/api/v1/geofences/{id}/active` | Toggle active |

## Internal (non-product)

| Method | Path | Summary |
|--------|------|---------|
| POST | `/internal/traccar/webhook` | Traccar event bridge |

See also: [`examples.md`](examples.md), [`implemented.md`](implemented.md).
