# ADR-0006: Local JWT and OIDC/JWKS skeleton

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-07-26 |
| **Deciders** | Ostoul platform |

## Context

Stub bearer auth is unsafe. We need real sessions for the API while staying ready for enterprise IdPs (Keycloak/Auth0) without shipping a full IdP in v1.

## Decision

- Primary: HS256 JWTs issued by Ostoul (`POST /auth/login`) with claims `sub`, `tenant_id`, `email`, `roles`.
- Secondary: OIDC/JWKS verifier skeleton enabled when `OSTOUL_OIDC_ISSUER` is set (RS256). Composite authenticator tries local JWT first, then OIDC.
- No Keycloak in compose yet.

## Consequences

### Positive

- Drop stub auth immediately
- Path to SSO without rewrite

### Negative / trade-offs

- Two verification paths to maintain
- Logout is client-side discard until denylist exists

## Alternatives considered

- Full Keycloak from day one — ops heavy
- API keys only — insufficient for console users
