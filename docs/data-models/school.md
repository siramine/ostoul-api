# School model

```
SchoolRun
  id, tenant_id
  name, direction: morning|afternoon
  status: scheduled|in_progress|completed
  vehicle_id?, driver_id?
  date

SchoolStop
  id, run_id, sequence
  name, lat, lng
  arrived_at?, departed_at?

Student
  id, tenant_id
  name, guardian_id?

Guardian
  id, tenant_id
  phone, email?
  auth: magic_link | sms_otp
```

School transport is split across three audiences: ops (Fleet Manager / web), driver (Ostoul Driver), and parent (Ostoul Guardian). Each has scoped API paths (`/school/*`, `/school/driver/*`, `/school/parent/*`).

Related: [school-transport](../features/school-transport.md) · [school-mobile-apps](../features/school-mobile-apps.md)
