# AnalyticsNotify (I6)

Derived insight and outbound notify paths: analytics rollups, in-app notification fan-out, mutation audit, and typed alert rules beyond overspeed-only evaluation.

## API

- `GET /notifications` — in-app inbox (`unread` query optional)
- `GET /notifications/unread-count` — badge source
- `POST /notifications/{id}/read` — mark one read
- `POST /notifications/read-all` — mark all read for caller
- `GET /audit` — includes live mutation rows (not seed-only)
- Overview `distance-trend` prefers `analytics_distance_day` rollups (falls back to live `trips` sum)
- Alert rules: typed evaluation for `overspeed`, `idle_timeout`, `harsh_braking`, `offline` (OpenAPI `ruleType` / `threshold`)

## Workers / jobs

- **notifications** Kafka consumer (`ostoul-notifications`) on `overspeed.detected`, `geofence.entered` / `exited`, `trip.started` → fan-out in-app rows to active `org_users`
- **analytics** Kafka consumer (`ostoul-analytics`) on `trip.ended` only → daily distance / trip-count rollups (position sample counts are off the GPS hot path; `analytics_position_day` dropped in `000097`)
- Alert worker evaluates typed rules on `position.received` and `device.offline`; still publishes `overspeed.detected` for notify/webhooks

## Web

- Topbar bell opens notification center panel (list + mark read / mark all)
- Badge = unread notification count (not open-alert count)
- Audit Log view already lists `GET /audit`

## Migration

`000010_analytics_notify_i6.sql` — `notifications`, `analytics_distance_day`, `analytics_position_day` (later dropped unused in `000097`), `audit_entries.occurred_at`
