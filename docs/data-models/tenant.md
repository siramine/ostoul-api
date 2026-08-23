# Tenant model

```
Tenant
  id              string   # org_atlas
  name            string
  plan            string   # starter | professional | enterprise
  created_at      timestamptz
  default_locale  string   # en | fr | ar (migration 000034)
  currency        string   # migration 000072
  logo_storage_key, report_header, report_footer  # branding (000056)
  mfa_required    bool     # migration 000073
  country_code    string   # planned: platform-control migration
  timezone        string   # planned: default UTC; platform-control migration
  internal_notes  string   # operator-only; never tenant-visible API

Subscription (status mirror)
  tenant_id   string
  plan        string
  status      string   # active | trialing | past_due | canceled | suspended | expired

User (auth)
  id            string
  email         string  # unique platform-wide
  name          string
  password_hash string
  status        string

TenantMembership
  tenant_id  string
  user_id    string
  role       string    # Admin | Dispatcher | Manager | Viewer | Driver | custom role id

OrgUser (catalog / Users UI)
  id         string
  tenant_id  string
  user_id    string?   # FK → users.id when linked
  name, email, role, status, mfa, last_active
```

- Multi-tenant root for all fleet data.
- `tenants.plan` drives entitlement checks (I8); see `GET /billing/subscription`.
- **Canonical tenant status** for billing/access: `subscriptions.status` (not a column on `tenants`).
- Auth identity lives in `users` + `tenant_memberships`.
- Catalog `org_users` rows link via `user_id` (same email as auth user for the seed dispatcher).
- Creating an org user also upserts `users` + membership so catalog and JWT identity stay aligned.
- API resolves tenant from JWT claims; `X-Org-Id` / `?org=` override requires membership (403 otherwise).
- Platform operators manage tenants via `/api/v1/platform/*` — see [platform-control.md](../features/platform-control.md) and [platform-operator.md](platform-operator.md).
