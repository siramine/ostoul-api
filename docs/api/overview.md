# API Contract Overview

Canonical machine-readable contract: [`../openapi.yaml`](../openapi.yaml).

Live Go routes: [`implemented.md`](implemented.md). Operations may carry `x-ostoul-status: stub` or `planned`.

## Conventions

### Versioning

All product routes: `/api/v1/...`

### Auth

```
Authorization: Bearer <jwt>
X-Org-Id: <tenantId>   # optional override when permitted (soft today)
```

- **Local JWT:** `POST /api/v1/auth/login` issues an HS256 token; `GET /auth/me` returns the principal.
- **OIDC:** optional JWKS path when `OSTOUL_OIDC_ISSUER` is set — skeleton (`stub`); full Keycloak deferred.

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

### Stub vs planned

- **stub** — route exists; side effect is incomplete (exports, SSO test/sync, OTA push, device configure/reboot, OIDC JWKS parse).
- **planned** — documented in OpenAPI for the UI contract; not registered in Go yet.

## Internal (non-product)

| Method | Path | Summary |
|--------|------|---------|
| POST | `/internal/traccar/webhook` | Traccar event bridge |

See also: [`examples.md`](examples.md), [`implemented.md`](implemented.md).
