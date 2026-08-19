# Installation model

```
InstallSession
  id, tenant_id
  device_id, vehicle_id?
  assigned_user_id?
  status: draft|in_progress|passed|failed
  created_at, completed_at?

ChecklistStep
  id, session_id
  step_id: imei|vehicle|assign|comms|gps|ext_power|ignition|photos|notes|result
  status: pending|passed|failed|skipped
  data: jsonb
```

Install sessions track the hardware-to-vehicle binding workflow. Pass requires at least one photo. The Installer app (`ostoul-installer`) owns the checklist loop; Fleet Manager can create sessions and watch live signals but not complete steps.

Related: [device-installation-workflow](../features/device-installation-workflow.md)
