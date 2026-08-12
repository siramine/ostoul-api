# Feature: MFA TOTP

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-12 |
| **Updated** | 2026-08-12 |
| **Wave** | IPC W2 |
| **Related** | [jwt-oidc-auth](jwt-oidc-auth.md) · [session-refresh-web](session-refresh-web.md) · [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (D3) |

## Goal / problem statement

`org_users.mfa` is a writable boolean with no challenge — the Users badge was hidden for honesty. Close the gap with real RFC 6238 TOTP enrollment, login challenge, recovery codes, and tenant-required policy.

## Locked decisions (D3)

| # | Decision |
|---|----------|
| **D3** | **TOTP first** (RFC 6238, 30s / 6 digits / SHA-1). WebAuthn deferred. MVP = user opt-in + Admin can require MFA for the tenant. |
| Crypto | Encrypt TOTP secrets at rest with existing `OSTOUL_SECRETS_KEY` (`internal/platform/secrets`). Production: MFA setup **fails closed** if the key is unset. |
| SoT | Table `user_mfa` is source of truth. `org_users.mfa` is a **derived cache** only (synced on enable/disable); list APIs join/read enrollment, never trust client writes to `mfa`. |
| Login | Password OK + MFA enrolled → short-lived `mfaToken` (`aud=ostoul_mfa`) → `POST /auth/mfa/totp/verify` → access + refresh. |
| SSO | **Skip Ostoul TOTP** on SSO callback (IdP MFA trusted for MVP). Documented; Admin-forced Ostoul MFA for SSO deferred. |
| Tenant policy | `tenants.mfa_required`. On password login: if required and user not enrolled → intermediate `mfaEnrollmentRequired` + enroll-scoped token (setup/confirm only). Enrolled users always challenged. |
| Badge | Web Users list shows MFA badge **only** when `mfaEnabled` (enrolled). |

## Scope

### In scope

- Feature contract + migration `user_mfa` + `tenants.mfa_required`
- Authenticated setup / confirm / disable
- Login MFA challenge + verify (TOTP or one-time backup code)
- Rate-limit verify (same login limiter family)
- Audit: `auth.mfa_enable`, `auth.mfa_disable`, `auth.mfa_challenge_ok`, `auth.mfa_challenge_fail`
- Web: Settings → Security enroll; login challenge screen; honest Users badge
- OpenAPI + `docs/api/implemented.md`

### Out of scope

- WebAuthn / passkeys
- SMS OTP MFA
- Forcing Ostoul MFA after SSO
- School parent / driver mobile MFA
- Breaking-glass Admin MFA reset UI (disable via password/backup only for the subject)

## API

| Method | Path | Auth | Behavior |
|--------|------|------|----------|
| POST | `/auth/mfa/totp/setup` | Bearer (session **or** enroll `mfaToken`) | Creates pending `user_mfa` row; returns `secret`, `otpauthUri` |
| POST | `/auth/mfa/totp/confirm` | same | Body `{ code }`; enables MFA; returns `backupCodes` **once** |
| POST | `/auth/mfa/totp/disable` | Bearer session | Body `{ password }` **or** `{ backupCode }` |
| POST | `/auth/login` | public | May return `{ mfaRequired, mfaToken, expiresIn }` or `{ mfaEnrollmentRequired, mfaToken, expiresIn }` instead of session |
| POST | `/auth/mfa/totp/verify` | public | Body `{ mfaToken, code }` (TOTP or backup); issues access + refresh |
| GET | `/auth/me` | Bearer | Includes `mfaEnabled` |
| PATCH | `/orgs` | Admin | Optional `mfaRequired` bool |
| GET | `/users` | Admin | `mfa` / `mfaEnabled` from `user_mfa.enabled_at`, not client fiction |

### MFA challenge token

- JWT HS256, `aud=ostoul_mfa`, `token_use=mfa_challenge` \| `mfa_enroll`, TTL **5 minutes**
- Rejected by normal `Authenticate` / `withAuth` (cannot call fleet APIs)
- Verify consumes challenge purpose only; enroll token only allows setup/confirm

## Database

```sql
CREATE TABLE user_mfa (
  user_id           TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret_encrypted  TEXT NOT NULL,
  enabled_at        TIMESTAMPTZ,
  backup_codes_hash TEXT[] NOT NULL DEFAULT '{}',
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE tenants ADD COLUMN mfa_required BOOLEAN NOT NULL DEFAULT false;
```

Pending enrollment: row exists with `enabled_at IS NULL`. Enabled: `enabled_at IS NOT NULL`.

## Audit / events

| Action | When |
|--------|------|
| `auth.mfa_enable` | Confirm succeeds |
| `auth.mfa_disable` | Disable succeeds |
| `auth.mfa_challenge_ok` | Verify succeeds |
| `auth.mfa_challenge_fail` | Verify rejects code (rate-limited attempts still audited when checked) |

## UI / web

- Login: if `mfaRequired` → TOTP/backup challenge; if `mfaEnrollmentRequired` → enroll then continue
- Settings → Security: status, enroll (QR/otpauth + confirm), show backup codes once, disable with password
- Users list: MFA column/badge only when enrolled (`mfaEnabled`)

## Tests

- TOTP confirm + login challenge + backup code once
- Tenant `mfa_required` enrollment path
- SSO login does not require Ostoul MFA
- Verify rate limit
- Production refuses setup without secrets key
- List users `mfa` reflects `user_mfa`, not stale boolean writes

## Exit criteria

- [x] Enrolled user cannot complete password login without TOTP (or unused backup)
- [x] Badge honest (`mfaEnabled` from enrollment)
- [x] Backup codes work once
- [x] `tenants.mfa_required` enforced on password login; SSO skip documented
