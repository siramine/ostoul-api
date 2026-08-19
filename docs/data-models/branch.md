# Branch model

```
Branch
  id, tenant_id
  name
  depot_lat?, depot_lng?
```

Branches are optional org subdivisions gated by the `branches` entitlement. Vehicles, drivers, and jobs can be scoped to a branch. `GET /me/branches` returns the user's allowed branch IDs.

Related: [branches-depots](../features/branches-depots.md)
