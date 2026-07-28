# DeviceInteg (I4)

Device control and geofences behave for real ingest: Traccar commands, presence consumers, map geometry edit, enter/exit alerts, and bidirectional driver assign.

## API

- `POST /devices/{id}/configure` — Traccar `custom` command when `OSTOUL_TRACCAR_API_TOKEN` is set; otherwise `503 unavailable`
- `POST /devices/{id}/reboot` — Traccar `deviceReboot` (same token requirement)
- `POST /drivers/{id}/assign-vehicle` — sets `vehicles.driver_id` and `drivers.vehicle_plate` (clears prior links)
- `POST /vehicles/{id}/assign-driver` — same bidirectional sync
- Geofence `PATCH` geometry (`ring` / center+radius) unchanged; used by map Save

## Workers

- `devices` consumer: `device.online` / `device.offline` → `devices.state` + `last_message_at`
- `alerts` consumer: `geofence.entered` / `geofence.exited` → alert rows (`geofence_enter` / `geofence_exit`)
- Matching active webhooks enqueue `webhook_deliveries` rows (`pending`); I5 delivery worker POSTs them

## Web

- Geofences map: **New geofence** starts map placement (circle/polygon); Save opens name form (no lat/lng typing)
- Edit existing: draw tools + Save PATCHes geometry
- Delete from the zone detail panel
- Driver detail “Assign vehicle” uses `assignDriverVehicle` with vehicle id picker
- Vehicle “Assign driver” refreshes vehicles + drivers catalogs
- Configure / Reboot toasts no longer claim stub

## Seed

- Polygon geofence `Casa Yard` with editable ring
- `geofence_events` use `entered`/`exited` (matches worker)
- Sample `geofence_enter` / `geofence_exit` alerts
- Webhooks subscribe to `geofence.entered` / `geofence.exited` / `overspeed.detected`

## Migration

`000008_device_integ_i4.sql` — `webhook_deliveries` table
