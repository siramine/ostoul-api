# ADR-0009: Keycloak in compose for local OIDC

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-01 |
| **Deciders** | Ostoul platform |

## Context

ADR-0006 shipped HS256 local JWT with an OIDC/JWKS skeleton. I8 needs production-ready verification **or** a local IdP in compose so SSO login can be exercised without Auth0.

## Decision

- Complete JWKS RSA key parse in `auth.JWKSAuthenticator` (discovery → `jwks_uri` → RSA public keys).
- Ship **Keycloak** under Docker Compose profile `oidc` (not part of the default stack) with realm `ostoul`.
- Keep HS256 Ostoul JWT as the session token after SSO callback; IdP tokens are verified once at login / as optional bearer when `OSTOUL_OIDC_ISSUER` is set.
- SSO connections store `client_id` / `client_secret` / `redirect_uri` and drive `GET/POST /auth/sso/*` login flows.

## Consequences

### Positive

- Local enterprise login path without rewriting auth
- Optional profile keeps default `compose up` light

### Negative / trade-offs

- Operators must start `--profile oidc` and configure connection client fields
- Two verification paths remain (Ostoul JWT + optional OIDC bearer)

## Alternatives considered

- Auth0-only / cloud IdP — slower for local CI
- Full Keycloak always-on in default compose — heavy for telemetry-focused days
