# Tenant model

```
Tenant
  id          string   # org_atlas
  name        string
  plan        string   # enterprise | …
```

- Multi-tenant root for all fleet data.
- Users belong to one or more tenants (membership table — future).
- API resolves tenant from token / `X-Org-Id`.
