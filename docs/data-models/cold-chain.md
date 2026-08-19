# Cold-chain model

```
ColdChainChannel
  id, tenant_id
  vehicle_id, label

ColdChainThreshold
  id, channel_id
  min_temp, max_temp, duration_minutes

ColdChainExcursion
  id, channel_id, tenant_id
  status: forming|open|closed
  started_at, ended_at?
  acked_at?, acked_by?

ShipmentProfile
  id, tenant_id
  name, setpoint_min, setpoint_max

Calibration
  id, channel_id
  calibrated_at, next_due_at?
  certificate_key?
```

Cold-chain monitors reefer temperatures via position attributes. Excursions form when readings breach thresholds and close when they return to range. Job-linked profiles copy setpoints to a job for the trip window.

Related: [cold-chain](../features/cold-chain.md)
