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

`distance_km` while **active** is GPS haversine in the trips worker; OSRM may rewrite it only on **complete**. Under consumer lag, a stale-vs-VCS skip after claim can leave active trips at **0 km** despite moving `positions` — future fix in [trip-alert.md](../features/trip-alert.md).
