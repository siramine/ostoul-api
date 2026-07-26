# Alert model

```
Alert
  id, tenant_id
  severity: critical|warning|info
  type: string          # overspeed, geofence.entry, …
  vehicle_id?
  status: active|acknowledged|resolved
  assigned_to?
  created_at
```

Rule engine and alert generation subscribe to the event bus; HTTP surface is for operator workflow (list/ack/resolve).
