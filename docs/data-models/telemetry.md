# Telemetry model

```
Position
  id            string
  tenant_id     string
  device_id     string   # Ostoul
  vehicle_id    string?
  lat, lng      float64
  speed_kmh     float64
  heading       float64
  altitude_m    float64?
  ignition      bool?
  recorded_at   timestamptz  # device/fix time
  received_at   timestamptz  # server ingest time
  attributes    jsonb
```

Never expose raw Traccar position DTOs on the product API. Use Timescale/hypertables later (ADR forthcoming).
