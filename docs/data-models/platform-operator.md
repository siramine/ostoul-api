# Platform operator model

Separate identity domain for Ostoul SaaS staff. **Not** stored in `users` / `tenant_memberships`.

See [ADR-0016](../adr/0016-platform-operator-trust-boundary.md) and [features/platform-control.md](../features/platform-control.md).

```
PlatformOperator
  id            string   # pop_…
  email         string   # unique
  name          string
  password_hash string
  roles         string[] # PlatformOwner | PlatformSupport | PlatformBilling | PlatformOps
  status        string   # active | disabled
  mfa_secret    string?  # encrypted TOTP
  mfa_enabled   bool
  created_at    timestamptz
  updated_at    timestamptz
  last_login_at timestamptz?

PlatformRefreshToken
  id            string
  operator_id   string   # FK platform_operators
  token_hash    string
  expires_at    timestamptz
  revoked_at    timestamptz?
  ip            string?
  user_agent    string?

PlatformTokenDenylist
  jti           string   # PK
  expires_at    timestamptz

PlatformAuditEntry (append-only)
  id                string   # pa_…
  operator_id       string
  operator_email    string
  action            string   # platform.tenant.create, platform.tenant.suspend, …
  target_tenant_id  string?
  target_resource   string?
  reason            string?
  before_data       jsonb?
  after_data        jsonb?
  ip                string?
  user_agent        string?
  request_id        string?
  occurred_at       timestamptz
```

## Roles → permissions (coarse)

| Role | Typical permissions |
|------|---------------------|
| **PlatformOwner** | All platform permissions + operator management |
| **PlatformBilling** | Read tenants; plan/status; suspend/reactivate |
| **PlatformSupport** | Read tenants, users, health, tenant audit; no billing mutations |
| **PlatformOps** | Platform health, cross-tenant DLQ; read tenants |

Permission keys: `platform.read`, `platform.write`, `platform.billing`, `platform.ops`, `platform.audit`, `platform.operators`.

## JWT claims (platform)

- `sub` = operator id
- `aud` = `ostoul_platform`
- **No** `tenant_id`
- `roles[]` = platform roles
- `mfa_verified` = true after MFA step (required for all platform routes except login/MFA setup)

## Bootstrap

First operator: `cmd/bootstrap-platform-operator` (no hard-coded emails). MVP does not expose public operator signup.
