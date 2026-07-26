# Feature: Local JWT and OIDC skeleton

| Field | Value |
|-------|-------|
| **Status** | implemented (JWT); stub (OIDC JWKS parse) |
| **Owner** | platform |
| **Created** | 2026-07-26 |
| **Updated** | 2026-07-26 |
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

- Future login screen

## Edge cases

- Invalid password
- X-Org-Id without membership

## Rollout plan

- Seed dispatcher user for local dev

## Open questions

- Password reset flow timing
- When to complete JWKS key parse vs keep local JWT only
