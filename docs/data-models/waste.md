# Waste model

```
WasteContract
  id, tenant_id
  name, municipality?

WasteRoute
  id, contract_id, tenant_id
  name, weekday_mask
  active: bool

WasteStop
  id, route_id, sequence
  name, lat, lng, radius_m?

WasteRun
  id, route_id, tenant_id
  date, status: scheduled|in_progress|completed|cancelled
  vehicle_id?, driver_id?

WasteRunStop (belongs_to WasteRun)
  id, run_id, stop_id
  status: pending|serviced|skipped|missed
  serviced_at?, photo_key?

WasteMiss
  id, run_id, stop_id
  date
```

Runs are generated from route weekday masks via `POST /waste/runs/generate`. Misses are created automatically when a run completes with unserviced stops.

Related: [waste-municipal](../features/waste-municipal.md)
