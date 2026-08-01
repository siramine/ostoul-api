# Feature: Identity Ent (I13)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |
| **Iteration** | I13 |
| **Related ADRs** | — (SAML left unsupported; OIDC only) |

## Goal / problem statement

Enterprise tenants need JIT SSO onboarding, SCIM user lifecycle, runtime feature flags that actually gate handlers, and logout that invalidates JWTs before expiry.

## Scope

### In scope

- JIT provision on SSO callback when no local `users` row (Enterprise / `sso` entitlement); audit `sso.jit_provision`
- Connection `defaultRole` for JIT role
- SCIM 2.0 Users: `GET/POST/PUT/PATCH/DELETE /api/v1/scim/v2/Users` with Bearer `scim_…` token
- Rotate SCIM token on SSO connection (`POST …/scim-token`); secret shown once
- `flags.Enabled` / `Allowed` / `Require` over `feature_flags.name`
- Gates: `ota.enabled` (opt-out, default on) on OTA start; `experimental.ws_fleet` (opt-in) on `/ws/fleet`
- Postgres JWT denylist + user revoke watermark; `POST /auth/logout` denylists `jti`; `POST /auth/revoke-all`
- SAML browser login remains rejected with clear 400

### Out of scope

- SAML ACS / assertion parse
- Full SCIM Groups / enterprise extension schemas
- Redis denylist (Postgres only; Redis removed in I7)

## Dependencies

- Domains: auth, catalog (SSO / org users / flags), billing (`sso` entitlement)
- Feature docs: [jwt-oidc-auth](jwt-oidc-auth.md), [commercial](commercial.md)

## API changes

| Method | Path | Notes |
|--------|------|-------|
| POST | `/auth/logout` | Denylists current JWT `jti` until expiry |
| POST | `/auth/revoke-all` | Invalidates all JWTs for user via `revoked_before` |
| POST | `/sso/connections/{id}/scim-token` | Rotate SCIM bearer; returns `scimToken` once |
| * | `/scim/v2/Users[/{id}]` | SCIM 2.0 Users (Bearer SCIM token) |
| GET | `/feature-flags` | Readable by any authenticated user (mutations still admin) |

SSO connection DTO adds `defaultRole`, `scimTokenConfigured`, optional one-shot `scimToken`.

## Database changes

- `migrations/000027_identity_ent_i13.sql`
  - `sso_connections.default_role`, `scim_token_hash`, `scim_token_prefix`, `scim_token_created_at`
  - `jwt_denylist`, `jwt_user_revocations`

## Feature flag key naming

| Key | Default when missing | Surfaces |
|-----|----------------------|----------|
| `ota.enabled` | **on** (opt-out) | `POST /ota/campaigns/{id}/start` + web Start |
| `experimental.ws_fleet` | **off** (opt-in) | `GET /ws/fleet` + web fleet socket |

Keys match `feature_flags.name` (case-insensitive). Prefer dotted namespaces: `domain.capability`.

## UI changes

- SSO view: SCIM base URL, token status, Generate/Rotate SCIM token, JIT default role on create/edit
- OTA Start respects `ota.enabled` when flag row exists and is disabled
- Fleet WS only connects when `experimental.ws_fleet` is enabled

## Edge cases

- JIT without Enterprise/`sso`: billing `plan_required` (no silent create)
- Existing user without membership: JIT membership path when entitlement allows
- SCIM DELETE → `org_users.status=disabled` (and linked `users` via UpdateOrgUser)
- Logout with API key / already-invalid token: still 204
- Tokens issued before I13 (no `jti`): logout is a no-op denylist; revoke-all still works via `iat`

## Rollout plan

- Migrate 27; re-seed flags `ota.enabled` + `experimental.ws_fleet` for demo tenant
- Rotate SCIM tokens after enabling base URL on each SSO connection
