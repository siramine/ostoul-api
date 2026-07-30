# Vehicle / fleet model

```
Fleet
  id, tenant_id, name, region

Vehicle
  id, tenant_id, fleet_id?
  plate, model
  status: moving|idling|parked|offline|maintenance|critical  # mirrored from current-state
  device_id?, driver_id?
  updated_at

VehicleCurrentState (canonical live snapshot)
  vehicle_id PK, tenant_id
  presence: online|offline|stale
  motion: moving|idling|parked
  device_id, attributes (JSONB)  # mirrored from last position.received
  lat, lng, speed_kmh, ignition, heading
  last_event_at, last_position_at, last_online_at
  stale_after (default 3m)
  override_status: ''|maintenance|critical
  updated_at
```

Live map / SSE / list enrichment read latest fixes from `vehicle_current_state`.
Trip history and single-vehicle latest still use `positions`.

`EffectiveStatus` = override if set, else offline when presence is offline/stale, else motion.
PATCH status only sets/clears override (`maintenance`/`critical`/`auto`).

Vehicle groups and classes are persisted (migrations + catalog API) and align with ostoul-web naming.
