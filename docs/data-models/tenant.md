# Tenant model

```
Tenant
  id          string   # org_atlas
  name        string
  plan        string   # enterprise | …

User (auth)
  id            string
  email         string  # unique
  name          string
  password_hash string
  status        string

TenantMembership
  tenant_id  string
  user_id    string
  role       string    # Dispatcher | Fleet Manager | Viewer | …

OrgUser (catalog / Users UI)
  id         string
  tenant_id  string
  user_id    string?   # FK → users.id when linked
  name, email, role, status, mfa, last_active
```

- Multi-tenant root for all fleet data.
- Auth identity lives in `users` + `tenant_memberships`.
- Catalog `org_users` rows link via `user_id` (same email as auth user for the seed dispatcher).
- Creating an org user also upserts `users` + membership so catalog and JWT identity stay aligned.
- API resolves tenant from JWT claims; `X-Org-Id` / `?org=` override requires membership (403 otherwise).
