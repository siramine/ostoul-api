# Immobilize model

```
ImmobilizeRequest
  id, tenant_id
  vehicle_id
  status: pending|approved|rejected|active|restored|failed
  requested_by, approved_by?
  requested_at, approved_at?, restored_at?
  reason?
```

Immobilize requests follow a two-person policy: one user requests, a different user approves (biometric + type plate). The API enforces a speed gate (`409 unsafe_to_immobilize` when the vehicle is moving). Enterprise + `immobilize` entitlement required.

Related: [remote-immobilization](../features/remote-immobilization.md)
