# Implemented API surface (Go handlers)

Canonical contract: [`../openapi.yaml`](../openapi.yaml). Status values:

- **implemented** — real handler + persistence (or JWT for auth)
- **stub** — handler returns success-shaped JSON without the real side effect (see OpenAPI `x-ostoul-status: stub`)
- **planned** — in OpenAPI only; not registered in Go (see `x-ostoul-status: planned`)

Source of truth for registration: `internal/transport/http/v1/handler.go` `routes()`.

## Product routes (`/api/v1`)

| Method | Path | Status | Notes |
|--------|------|--------|-------|
| GET | `/health`, `/api/v1/health` | implemented | Liveness |
| POST | `/auth/login` | implemented | Local JWT |
| GET | `/auth/me` | implemented | |
| POST | `/auth/logout` | implemented | Client discard |
| GET | `/overview/stats` | implemented | |
| GET | `/vehicles/positions` | implemented | Latest positions |
| GET | `/stream/positions` | implemented | SSE; auth via Bearer or `access_token` query |
| GET | `/map/cities` | implemented | Unique cities from sites (Morocco XY→lat/lng) |
| GET/POST | `/fleets` | implemented | |
| GET | `/fleets/{id}` | implemented | |
| GET/POST | `/vehicles` | implemented | |
| GET/PATCH | `/vehicles/{id}` | implemented | |
| POST | `/vehicles/{id}/assign-driver` | implemented | |
| GET/POST | `/devices` | implemented | |
| GET | `/devices/{id}` | implemented | |
| POST | `/devices/{id}/configure` | stub | Accepts; no Traccar command yet |
| POST | `/devices/{id}/reboot` | stub | Accepts; no Traccar command yet |
| POST | `/devices/{id}/unassign` | implemented | |
| GET | `/alerts` | implemented | |
| POST | `/alerts/bulk-acknowledge` | implemented | |
| POST | `/alerts/bulk-resolve` | implemented | |
| GET | `/alerts/{id}` | implemented | |
| POST | `/alerts/{id}/acknowledge` | implemented | |
| POST | `/alerts/{id}/resolve` | implemented | |
| POST | `/alerts/{id}/assign` | implemented | |
| GET | `/trips` | implemented | |
| GET | `/trips/{id}` | implemented | |
| GET/POST | `/geofences` | implemented | |
| GET/PATCH/DELETE | `/geofences/{id}` | implemented | |
| PATCH | `/geofences/{id}/active` | implemented | |
| GET/POST | `/alert-rules` | implemented | |
| PATCH/DELETE | `/alert-rules/{id}` | implemented | |
| GET/POST | `/drivers` | implemented | |
| GET/PATCH | `/drivers/{id}` | implemented | |
| GET/POST | `/assets` | implemented | |
| GET/PATCH/DELETE | `/assets/{id}` | implemented | |
| GET/POST | `/vehicle-classes` | implemented | |
| PATCH/DELETE | `/vehicle-classes/{id}` | implemented | |
| GET/POST | `/vehicle-groups` | implemented | |
| PATCH/DELETE | `/vehicle-groups/{id}` | implemented | |
| GET/POST | `/co-pairs` | implemented | |
| PATCH | `/co-pairs/{id}` | implemented | |
| GET | `/maintenance` | implemented | Alias of `GET /work-orders` |
| GET/POST | `/work-orders` | implemented | |
| GET/PATCH | `/work-orders/{id}` | implemented | |
| GET/POST | `/sites` | implemented | |
| GET/PATCH/DELETE | `/sites/{id}` | implemented | |
| GET/POST | `/compliance/documents` | implemented | |
| GET | `/compliance/ifta/crossings` | implemented | |
| GET/POST | `/webhooks` | implemented | CRUD only |
| GET/PATCH/DELETE | `/webhooks/{id}` | implemented | Delivery worker deferred (I5) |
| GET/POST | `/device-models` | implemented | |
| PATCH/DELETE | `/device-models/{id}` | implemented | |
| GET/POST | `/firmware` | implemented | |
| GET/POST | `/ota/campaigns` | implemented | Campaign rows in Postgres |
| GET | `/ota/campaigns/{id}` | implemented | |
| POST | `/ota/campaigns/{id}/start` | stub | Status flip only; no device push |
| POST | `/ota/campaigns/{id}/pause` | stub | Status flip only |
| POST | `/ota/campaigns/{id}/resume` | stub | Status flip only |
| POST | `/ota/campaigns/{id}/cancel` | stub | Status flip only |
| POST | `/ota/campaigns/{id}/retry-failed` | stub | No device protocol |
| POST | `/ota/campaigns/{id}/duplicate` | implemented | Clones campaign row |
| GET/POST | `/users` | implemented | Org users table |
| PATCH | `/users/{id}` | implemented | |
| GET/POST | `/api-keys` | implemented | Keys stored; auth path deferred (I5) |
| POST | `/api-keys/{id}/rotate` | implemented | |
| POST | `/api-keys/{id}/revoke` | implemented | |
| GET | `/audit` | implemented | |
| GET/POST | `/feature-flags` | implemented | |
| PATCH/DELETE | `/feature-flags/{id}` | implemented | |
| GET/POST | `/gdpr/requests` | implemented | Request rows; worker deferred (I8) |
| GET/POST | `/sso/connections` | implemented | CRUD |
| PATCH/DELETE | `/sso/connections/{id}` | implemented | |
| POST | `/sso/connections/{id}/test` | stub | Always success; no IdP call |
| POST | `/sso/connections/{id}/sync` | stub | Updates `lastSync` only |
| POST | `/exports` | stub | Synthetic job id; no file |
| GET | `/exports/{id}` | stub | Always `ready` with empty download URL |

## Internal (not in public OpenAPI product surface)

| Method | Path | Status |
|--------|------|--------|
| POST | `/internal/traccar/webhook` | implemented |

## Planned in OpenAPI (not registered)

| Method | Path | Target iteration |
|--------|------|------------------|
| GET | `/orgs` | I1 |
| GET | `/overview/status-distribution` | I3 |
| GET | `/overview/distance-trend` | I3 |
| GET | `/overview/active-trips` | I3 |
| GET | `/overview/recent-alerts` | I3 |
| POST | `/vehicles/{id}/schedule-service` | I5/K |
| GET | `/trips/{id}/route` | I3 |
| GET | `/trips/{id}/events` | I3 |
| GET | `/trips/{id}/series` | I3 |
| POST | `/drivers/{id}/assign-vehicle` | I4 |
| GET | `/ota/campaigns/{id}/devices` | I5 |
| GET | `/webhooks/{id}/deliveries` | I5 |
| GET/POST | `/scim/v2/Users` | I8 |
| GET | `/stream/alerts` | later (I2 shipped SSE positions only) |
| GET | `/ws/fleet` | later (I2 shipped SSE positions only) |

## Auth notes

- Local JWT login is real (`POST /auth/login`). OIDC JWKS verifier is **stub**/skeleton until `OSTOUL_OIDC_ISSUER` parsing is complete.
- Seed login: `dispatcher@atlas-transport.ma` / `password`.

Conventions: [overview.md](overview.md).
