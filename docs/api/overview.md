# API Contract Overview

Canonical machine-readable contract: [`../openapi.yaml`](../openapi.yaml).

Live Go routes: [`implemented.md`](implemented.md). Operations may carry `x-ostoul-status: stub` or `planned`.

## Conventions

### Versioning

All product routes: `/api/v1/...`

### Auth

```
Authorization: Bearer <jwt>
X-Org-Id: <tenantId>   # optional override; 403 if caller is not a member
```

- **Local JWT:** `POST /api/v1/auth/login` issues an HS256 token; `GET /auth/me` returns the principal.
- **OIDC:** JWKS RSA verifier when `OSTOUL_OIDC_ISSUER` is set; Keycloak via compose profile `oidc` (ADR-0009).
- **SSO login:** `GET/POST /auth/sso/discover|start|callback` → Ostoul JWT (I8).
- **SSO admin:** connection CRUD + metadata `/test` + email-domain `/sync` (not SCIM).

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

- **stub** — route exists; side effect incomplete (see [implemented.md](implemented.md) remaining stubs).
- **planned** — documented in OpenAPI for the UI contract; not registered in Go yet.

Exports, SSO test/sync, OIDC JWKS, OTA lifecycle, SCIM Users, JIT SSO, JWT denylist, Stripe billing (when configured), and GDPR export download are **implemented** (not stubs).

## Internal (non-product)

Served by **`cmd/ingest-http`** (default `:8083`), not the public product API.

| Method | Path | Summary |
|--------|------|---------|
| POST | `/internal/traccar/webhook` | Traccar event bridge (requires `X-Ostoul-Webhook-Secret`) |

See also: [`examples.md`](examples.md), [`implemented.md`](implemented.md).
