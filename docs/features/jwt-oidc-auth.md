# Feature: Local JWT and OIDC skeleton

| Field | Value |
|-------|-------|
| **Status** | implemented (JWT); stub (OIDC JWKS parse) |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 (I1 AuthShell) |
| **Related ADRs** | ADR-0006 |

## Goal / problem statement

Replace stub auth with JWT login and a Keycloak-ready JWKS verifier.

## Scope

### In scope

- login / me / logout
- HS256 JWT (real)
- OIDC JWKS skeleton when `OSTOUL_OIDC_ISSUER` is set — discovery/fetch only; JWK parse remains stub

### Out of scope

- Full Keycloak compose
- Token denylist
- Production-ready OIDC verification

## Dependencies

- users, tenants tables

## API changes

- `POST /api/v1/auth/login`, `GET /api/v1/auth/me`, `POST /api/v1/auth/logout`

## Database changes

- users password_hash, seed user

## Event changes

- None

## UI changes

- Web login screen; session restore via `/auth/me`; logout clears local token

## Edge cases

- Invalid password
- Login with no tenant membership → 403 (no org_atlas fallback)
- X-Org-Id / `?org=` without membership → 403 (hard reject)
- Catalog org user without `user_id` (invite-only until password set)

## Rollout plan

- Seed dispatcher user for local dev (`dispatcher@atlas-transport.ma` / `password`)
- Seed org_users row for dispatcher uses `id = user_id = user_dispatcher`
## Open questions

- Password reset flow timing
- When to complete JWKS key parse vs keep local JWT only
