# Job model

```
Job
  id, tenant_id
  customer_name, customer_phone?
  status: open|assigned|in_progress|completed|failed|cancelled
  assignee_id? (driver)
  vehicle_id?
  created_at, started_at?, completed_at?
  eta_at?
  priority: normal|urgent

Stop (belongs_to Job)
  id, job_id
  sequence
  address, lat, lng
  status: pending|arrived|completed|skipped
  arrived_at?, completed_at?

POD (belongs_to Stop)
  id, stop_id
  kind: photo|signature
  blob_key
```

Jobs are the core dispatch unit. Field-service jobs extend via `field_service_job_ext` (preset, SLA, proof-pack). Cold-chain jobs may link a `shipment_profile`.

Related: [dispatch-jobs](../features/dispatch-jobs.md) · [dispatch-gates](../features/dispatch-gates.md) · [field-service](../features/field-service.md)
