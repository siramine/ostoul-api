# Feature: Local JWT and OIDC

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-08-01 (I8 Commercial) |
| **Related ADRs** | ADR-0006, ADR-0009 |

## Goal / problem statement

Replace stub auth with JWT login and production-ready JWKS verification; support Keycloak-backed SSO login.

## Scope

### In scope

- login / me / logout
- HS256 JWT (real)
- OIDC JWKS verifier when `OSTOUL_OIDC_ISSUER` is set — discovery + RSA JWK parse
- SSO login flows: discover / start / callback
- Keycloak in compose profile `oidc`

### Out of scope

- Token denylist
- SAML browser login (OIDC only for login)

## Dependencies

- users, tenants, sso_connections tables

## API changes

- `POST /api/v1/auth/login`, `GET /api/v1/auth/me`, `POST /api/v1/auth/logout`
- `GET /api/v1/auth/sso/discover`, `POST /api/v1/auth/sso/start`, `POST /api/v1/auth/sso/callback`

## Database changes

- SSO `client_id` / `client_secret` / `redirect_uri` (I8)

## UI changes

- Web login screen; SSO continue; session restore via `/auth/me`
