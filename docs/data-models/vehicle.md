# Vehicle / fleet model

```
Fleet
  id, tenant_id, name, region

Vehicle
  id, tenant_id, fleet_id?
  plate, model
  status: moving|idling|parked|offline|maintenance|critical
  device_id?, driver_id?
  updated_at
```

Vehicle groups and classes are persisted (migrations + catalog API) and align with ostoul-web naming.
