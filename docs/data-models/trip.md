# Trip model

```
Trip
  id, tenant_id
  vehicle_id, driver_id?
  status: active|completed|interrupted|invalid
  started_at, ended_at?
  distance_km
```

Trips are **derived** in Ostoul from telemetry events — not imported as Traccar “trips reports” as source of truth.
