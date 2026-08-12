# Feature: Session refresh (web + optional cookies)

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-12 |
| **Updated** | 2026-08-12 |
| **Wave** | IPC W1 |
| **Related** | [jwt-oidc-auth](jwt-oidc-auth.md) · [identity-ent](identity-ent.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (D1/D2) |

## Goal / problem statement

API already issues rotatable refresh tokens (`POST /auth/refresh`, D2 JSON body). ostoul-web ignored them and kept the access JWT in `localStorage`, so the real session was a long-lived XSS-exposed token.

Close that gap: web stores/rotates refresh, keeps access in memory, silently re-auths on 401, and optionally supports HttpOnly cookie refresh behind a flag.

## Locked decisions (D1 / D2)

| # | Decision |
|---|----------|
| **D1** | **JSON-body refresh remains primary** (same contract as native / school mobile). HttpOnly cookie session is **Phase B** only, behind `OSTOUL_SESSION_COOKIES=1` — not a rewrite of the refresh store. |
| **D2** | Production default access TTL **≤1h** (`OSTOUL_JWT_TTL`; already 1h outside development). Refresh TTL unchanged (`OSTOUL_JWT_REFRESH_TTL`, default 30d). |

## Scope

### In scope

- Feature contract for ostoul-web session storage + 401 interceptor
- Persist refresh as `ostoul_refresh` in `localStorage`; access JWT **in memory only**
- Single-flight `POST /auth/refresh` on authenticated 401; retry once; fail → logout
- Logout: denylist access `jti` + revoke refresh tokens for subject; clear local storage + cookie when set
- API audit / fix gaps so org session issuers return `refreshToken` + `refreshExpiresIn` when the store is configured
- Phase B: `Set-Cookie` refresh when `OSTOUL_SESSION_COOKIES=1`; refresh accepts **cookie or body**; CSRF via `X-Ostoul-Requested-With` when the refresh cookie is present on mutating requests

### Out of scope

- MFA / login challenge (W2)
- School parent native storage (already D2 JSON)
- Changing refresh store schema
- Cross-site cookie topology for split API/web domains (see open questions in closure plan §10)

## API audit (org users)

| Flow | Returns refresh? | Notes |
|------|------------------|--------|
| `POST /auth/login` | yes | When refresh store configured |
| `POST /auth/refresh` | yes | Rotates |
| `POST /auth/signup` | **gap → fixed in W1** | Was omitting fields after `Login` |
| `POST /auth/accept-invite` | **gap → fixed in W1** | Same |
| `POST /auth/sso/callback` | **gap → fixed in W1** | SSO signed access only; now issues refresh |
| `POST /auth/reset-password` | n/a | Does not issue session (login after) |
| `POST /auth/verify-email` | n/a | Does not issue session |

## Client storage (Phase A — default)

| Token | Where | Lifetime |
|-------|--------|----------|
| Access JWT | **Memory** (`getToken`) | Access TTL (≤1h prod) |
| Refresh | `localStorage` key `ostoul_refresh` | Until rotate / logout / expiry |
| Tenant / email | `localStorage` (`ostoul_tenant`, `ostoul_email`) | UX only |

Legacy `ostoul_token` in `localStorage`: one-time migrate into memory on load, then remove. Without a refresh token, expiry still forces re-login.

### Interceptor

On `401` for authenticated calls (not login/refresh/signup/… bootstrap paths):

1. Single-flight `POST /auth/refresh` with `{ refreshToken }` (and `credentials: 'include'` for Phase B).
2. On success: store new access + rotated refresh; retry original once.
3. On failure: clear session + invoke `onUnauthorized`.

### Logout

1. `POST /auth/logout` (Bearer access) — server denylists `jti` and revokes refresh rows for the subject.
2. Clear memory access + `ostoul_refresh` (+ legacy keys).
3. When cookie mode was used, server clears `ostoul_refresh` cookie.

`POST /auth/revoke-all` remains the Admin/user “sign out everywhere” tool (JWT watermark **and** refresh revoke).

## Phase B — cookies (`OSTOUL_SESSION_COOKIES=1`)

| Item | Behavior |
|------|----------|
| Cookie name | `ostoul_refresh` |
| Attributes | `HttpOnly`; `Secure` when `OSTOUL_ENV!=development`; `SameSite=Lax`; `Path=/api/v1/auth`; `Max-Age` = refresh TTL |
| Issue | Set on login / refresh / signup / accept-invite / SSO callback when a refresh token is issued |
| Refresh | Body `refreshToken` **or** cookie value (body wins if both) |
| Clear | Logout / revoke-all clear cookie |
| CSRF | If request carries `ostoul_refresh` cookie and method is unsafe → require non-empty `X-Ostoul-Requested-With` |
| CORS | Allow header `X-Ostoul-Requested-With` (credentials already allowed) |

JSON body refresh remains valid with the flag on (native apps unchanged).

**Deploy note:** Cookie session needs API and web on a shared parent domain (or same-origin proxy). Confirm topology before enabling in production.

## Dependencies

- `auth_refresh_tokens` + `AppService.RefreshSession` / `IssueRefresh`
- JWT denylist (I13 logout)
- ostoul-web `src/lib/api/client.ts`

## API / config changes

| Change | Detail |
|--------|--------|
| Env | `OSTOUL_SESSION_COOKIES` (`1` / `true` enables Phase B; default off) |
| Responses | Signup / accept-invite / SSO include refresh fields |
| `POST /auth/refresh` | Cookie or body |
| `POST /auth/logout` | Revoke refresh for subject; clear cookie when flag on |
| `POST /auth/revoke-all` | Also revoke refresh tokens for subject |

## Database changes

None.

## UI / web changes

- Session helpers + interceptor in `client.ts`
- Login / signup / SSO / accept-invite persist refresh
- `restoreSession`: refresh when access missing; then `/auth/me`
- No new screens

## Tests

- Web: interceptor single-flight, rotate storage, logout clears refresh, restore via refresh
- API: cookie-mode refresh (cookie-only + body), CSRF rejection without header when cookie present, Set-Cookie on login when flag on

## Exit criteria

- [x] Fresh login → access expires → UI recovers without re-login (refresh path)
- [x] Logout revokes refresh server-side and clears client
- [x] Prod default access TTL ≤1h (unchanged config default)
- [x] Phase B off by default; on when `OSTOUL_SESSION_COOKIES=1`
