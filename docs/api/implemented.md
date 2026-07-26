# Implemented API surface (Go handlers)

Marked against `docs/openapi.yaml` with status `implemented` for tracking.

| operationId | Path | Status |
|-------------|------|--------|
| getHealth | GET /api/v1/health | implemented |
| login | POST /api/v1/auth/login | implemented |
| getMe | GET /api/v1/auth/me | implemented |
| logout | POST /api/v1/auth/logout | implemented |
| getOverviewStats | GET /api/v1/overview/stats | implemented |
| listVehiclePositions | GET /api/v1/vehicles/positions | implemented |
| listFleets / createFleet / getFleet | /api/v1/fleets | implemented |
| listVehicles / createVehicle / getVehicle | /api/v1/vehicles | implemented |
| listDevices / provisionDevice / getDevice | /api/v1/devices | implemented |
| listAlerts / getAlert / acknowledge / resolve | /api/v1/alerts | implemented |
| listTrips / getTrip | /api/v1/trips | implemented |
| listGeofences / createGeofence / getGeofence / setGeofenceActive | /api/v1/geofences | implemented |

Internal: `POST /internal/traccar/webhook` (not in public OpenAPI product surface).

Conventions: see [overview.md](overview.md). Seed login: `dispatcher@atlas-transport.ma` / `password`.
