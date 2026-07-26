# Device model

```
Device
  id                string   # Ostoul primary key
  tenant_id         string
  imei              string
  serial            string
  model             string
  vehicle_id        string?
  state             online|delayed|offline|unassigned|updating|failed
  firmware          string?
  traccar_device_id string?  # mapping only
  last_message_at   timestamptz?

DeviceMapping
  ostoul_device_id
  traccar_device_id
  tenant_id
```

Ostoul is the registry of record. Traccar devices are provisioned/synced through the adapter when needed.
