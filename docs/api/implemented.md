# Implemented API surface (Go handlers)

Canonical contract: [`../openapi.yaml`](../openapi.yaml). Status values:

- **implemented** — real handler + persistence (or JWT for auth)
- **stub** — handler returns success-shaped JSON without the real side effect (see OpenAPI `x-ostoul-status: stub`)
- **planned** — in OpenAPI only; not registered in Go (see `x-ostoul-status: planned`)

Source of truth for registration: `internal/transport/http/v1/handler.go` `routes()`.
Entitlement → route map: [entitlement-matrix.md](entitlement-matrix.md) (IPC W12).

## Product routes (`/api/v1`)

| Method | Path | Status | Notes |
|--------|------|--------|-------|
| GET | `/health`, `/api/v1/health` | implemented | Liveness (no DB) |
| GET | `/ready`, `/api/v1/ready` | implemented | Readiness; Postgres ping when store=postgres; soft `routing` status when `OSTOUL_OSRM_URL` set (never fails ready if OSRM down) |
| POST | `/auth/login` | implemented | Local JWT + refresh token (D2 JSON body); optional `ostoul_refresh` cookie when `OSTOUL_SESSION_COOKIES=1`; rejects non-`active` / unverified email; rate-limited; MFA enrolled → `{ mfaRequired, mfaToken }`; tenant `mfa_required` + not enrolled → `{ mfaEnrollmentRequired, mfaToken }` (IPC W2) |
| POST | `/auth/refresh` | implemented | O12 S2b / IPC W1; rotate refresh → new access + refresh (`{ refreshToken }` and/or cookie); user + guardian subjects |
| POST | `/auth/signup` | implemented | Self-serve tenant + Admin (starter); requires `acceptTerms`; consent rows; `OSTOUL_SIGNUP_ENABLED`; email verify when SMTP set; returns refresh when store configured |
| POST | `/auth/verify-email` | implemented | One-time token confirm |
| POST | `/auth/resend-verification` | implemented | Always 200 (no enumeration) |
| POST | `/auth/forgot-password` | implemented | Always 200; email when SMTP set |
| POST | `/auth/reset-password` | implemented | Token + new password (≥12) |
| POST | `/auth/change-password` | implemented | Authenticated current→new |
| POST | `/auth/accept-invite` | implemented | Invite token → active + JWT + refresh |
| POST | `/auth/mfa/totp/setup` | implemented | IPC W2; pending secret + otpauth URI; session or enroll `mfaToken`; encrypt with `OSTOUL_SECRETS_KEY` (fail closed in production) |
| POST | `/auth/mfa/totp/confirm` | implemented | Enable MFA + backup codes once; enroll token also issues session |
| POST | `/auth/mfa/totp/disable` | implemented | Password or backup code |
| POST | `/auth/mfa/totp/verify` | implemented | Challenge `mfaToken` + TOTP/backup → access + refresh; rate-limited; audit ok/fail |
| GET | `/auth/me` | implemented | Includes `mfaEnabled`, `notificationPrefs.webpush`, `providers.webpush`, `vapidPublicKey` when VAPID set (IPC W8) |
| POST | `/auth/me/push-tokens` | implemented | M0; org JWT; `appId` = `fleet_manager` \| `ostoul_driver` \| `ostoul_install`; FCM/APNs send when env set |
| DELETE | `/auth/me/push-tokens/{id}` | implemented | M0; unregister org mobile push token |
| POST | `/auth/logout` | implemented | Denylists JWT `jti` (I13) + revokes refresh for subject; clears cookie when session cookies on |
| POST | `/auth/revoke-all` | implemented | User-wide JWT revoke watermark + refresh revoke |
| GET | `/overview/stats` | implemented | Requires `analytics` entitlement (Pro+) |
| GET | `/overview/status-distribution` | implemented | Vehicle status counts; `analytics` |
| GET | `/overview/distance-trend` | implemented | Daily trip distance series; `analytics` |
| GET | `/overview/active-trips` | implemented | Enriched active trip strip; `analytics` |
| GET | `/overview/recent-alerts` | implemented | Enriched recent alerts; `analytics`; optional rental attribution join |
| GET | `/analytics/hub/catalog` | implemented | Report template library with per-tenant `entitled` flags; entitlement `analytics` (COMP-04 Slice A) |
| GET | `/analytics/hub/summary` | implemented | Cross-domain executive rollup (`source=executive_snapshot`); optional `from`/`to`; default current calendar month UTC; entitlement `analytics` (COMP-04 Slice A) |
| GET | `/vehicles/positions` | implemented | Entitlement `fleet`; optional `rentalAgreementId`/`customerId` when `rental` entitlement |
| GET | `/stream/positions` | implemented | SSE; LISTEN/NOTIFY wake + 45s reconcile (I15); auth Bearer / `X-Api-Key` (org `?access_token=` rejected in production; non-prod gated by `OSTOUL_ALLOW_QUERY_ACCESS_TOKEN`); entitlement `fleet`; rental attribution enrich |
| GET | `/stream/alerts` | implemented | SSE; LISTEN/NOTIFY wake + 45s reconcile (I15); same org stream auth as positions; entitlement `alerts` |
| GET | `/ws/fleet` | implemented | WebSocket; LISTEN/NOTIFY multiplex (I15); flag `experimental.ws_fleet`; auth Bearer / `Sec-WebSocket-Protocol` `bearer.<jwt>` (org query JWT gated like streams); entitlement `fleet` |
| GET | `/map/cities` | implemented | Unique cities from sites (Morocco XY→lat/lng); entitlement `fleet` |
| GET/POST | `/fleets` | implemented | Entitlement `fleet` (all paid plans) |
| GET | `/fleets/{id}` | implemented | Entitlement `fleet` |
| GET/POST | `/vehicles` | implemented | Expanded create fields + photo |
| GET/PATCH | `/vehicles/{id}` | implemented | Expanded update fields; S5 `schoolPositionSource` optional override (empty = tenant school default) |
| GET | `/vehicles/{id}/service-history` | implemented | Completed/in-progress maintenance history + blocking status + cost history for vehicle detail (COMP-01 Slice B) |
| GET | `/vehicles/{id}/return-to-depot` | implemented | Free-flow ETA to home branch (or `?branchId=`); requires `branches` entitlement + depot lat/lng + live position |
| PUT/DELETE | `/vehicles/{id}/photo` | implemented | Profile photo multipart |
| POST | `/vehicles/{id}/assign-driver` | implemented | |
| GET | `/files/{entityType}/{entityId}/photo` | implemented | Auth photo stream |
| GET/POST | `/devices` | implemented | Entitlement `fleet`; list attaches VCS `signal`/`battery`/`extPower`/`diagUpdatedAt` when present |
| GET | `/devices/{id}` | implemented | Entitlement `fleet`; same VCS diagnostics as list |
| POST | `/devices/{id}/configure` | implemented | Entitlement `fleet`; Traccar `custom` when token set; else 503 |
| POST | `/devices/{id}/reboot` | implemented | Entitlement `fleet`; Traccar `deviceReboot` when token set; else 503 |
| POST | `/devices/{id}/unassign` | implemented | Entitlement `fleet` |
| GET | `/alerts` | implemented | Entitlement `alerts`; enriched (plate/driver/city); ack/resolve timestamps; optional rental attribution |
| POST | `/alerts/bulk-acknowledge` | implemented | Entitlement `alerts` |
| POST | `/alerts/bulk-resolve` | implemented | Entitlement `alerts` |
| GET | `/alerts/{id}` | implemented | Entitlement `alerts`; enriched; optional rental attribution |
| POST | `/alerts/{id}/acknowledge` | implemented | Entitlement `alerts`; sets acknowledgedAt |
| POST | `/alerts/{id}/resolve` | implemented | Entitlement `alerts`; sets resolvedAt |
| POST | `/alerts/{id}/assign` | implemented | Entitlement `alerts` |
| PATCH | `/alerts/{id}/notes` | implemented | Entitlement `alerts`; persist dispatcher notes (I10) |
| GET | `/trips` | implemented | Entitlement `trips`; enriched list (plate/driver/from/to); optional rental attribution |
| GET | `/trips/{id}` | implemented | Entitlement `trips`; enriched trip detail; optional rental attribution |
| GET | `/trips/{id}/route` | implemented | Entitlement `trips`; GPS breadcrumbs (tiered: ~1/min when older than hot window); trips ended >hot window with stored match prefer that path (TSO S6.5); `?matched=1` prefers stored OSRM match (R3b) else ephemeral `matchedGeometry` when routing on |
| GET | `/trips/{id}/events` | implemented | Entitlement `trips`; start/end + geofence/alert timeline |
| GET | `/trips/{id}/series` | implemented | Entitlement `trips`; speed/fuel series from positions |
| GET/POST | `/geofences` | implemented | Entitlement `fleet` |
| GET/PATCH/DELETE | `/geofences/{id}` | implemented | Entitlement `fleet` |
| PATCH | `/geofences/{id}/active` | implemented | Entitlement `fleet` |
| GET/POST | `/alert-rules` | implemented | Entitlement `alerts`; `ruleType` allowlist (IPC W8) |
| PATCH/DELETE | `/alert-rules/{id}` | implemented | Entitlement `alerts` |
| GET/POST | `/drivers` | implemented | Expanded create fields + photo; O7: employeeId, employmentStatus, email |
| GET/PATCH | `/drivers/{id}` | implemented | |
| GET/PATCH | `/drivers/reminder-settings` | implemented | Entitlement `driver_compliance` (Pro+); API hourly ticker |
| GET/POST | `/drivers/{id}/documents` | implemented | Profile document attachments |
| GET | `/drivers/{id}/documents/{docId}/download` | implemented | |
| DELETE | `/drivers/{id}/documents/{docId}` | implemented | |
| GET/POST | `/drivers/{id}/training` | implemented | Training records |
| PATCH/DELETE | `/drivers/{id}/training/{trainingId}` | implemented | |
| GET/POST | `/drivers/{id}/incidents` | implemented | Manual incident registry |
| PATCH/DELETE | `/drivers/{id}/incidents/{incidentId}` | implemented | |
| GET | `/drivers/{id}/safety` | implemented | IPC W4 daily score + score explanation; entitlement `driver_safety`; null when no row |
| GET | `/drivers/{id}/safety/history` | implemented | Daily score history (`from`/`to`/`days`) |
| GET | `/safety/summary` | implemented | Fleet safety rollup + coaching SLA counts + formula explanation; entitlement `driver_safety` (COMP-07 Slice A) |
| GET/POST | `/coaching` | implemented | Coaching queue list/create with SLA fields; optional `sla=` filter; create via `alertId` alone; Viewer read / Write create |
| PATCH | `/coaching/{id}` | implemented | Status/notes; Write |
| PUT/DELETE | `/drivers/{id}/photo` | implemented | Profile photo multipart |
| POST | `/drivers/{id}/assign-vehicle` | implemented | Sets vehicle.driver_id + driver.vehicle_plate |
| GET/POST | `/assets` | implemented | Expanded create fields + photo |
| GET/PATCH/DELETE | `/assets/{id}` | implemented | |
| PUT/DELETE | `/assets/{id}/photo` | implemented | Profile photo multipart |
| GET/POST | `/vehicle-classes` | implemented | |
| PATCH/DELETE | `/vehicle-classes/{id}` | implemented | |
| GET/POST | `/vehicle-groups` | implemented | |
| PATCH/DELETE | `/vehicle-groups/{id}` | implemented | |
| GET/POST | `/co-pairs` | implemented | |
| PATCH | `/co-pairs/{id}` | implemented | |
| GET | `/maintenance` | implemented | Alias of `GET /work-orders` |
| GET/POST | `/work-orders` | implemented | |
| GET/PATCH | `/work-orders/{id}` | implemented | |
| GET/POST | `/sites` | implemented | Optional `branchId`; list honors branch scope when `branches` entitlement active |
| GET/PATCH/DELETE | `/sites/{id}` | implemented | |
| GET/POST | `/compliance/documents` | implemented | Multipart file upload + JSON metadata fallback |
| GET | `/compliance/documents/{id}/download` | implemented | Auth file stream |
| GET | `/compliance/ifta/crossings` | implemented | |
| GET/POST | `/compliance/filings` | implemented | IPC W5 draft list/create; workflow only (no EDI) |
| POST | `/compliance/filings/{id}/package` | implemented | Links `export_jobs` resource `ifta` for period |
| POST | `/compliance/filings/{id}/submit` | implemented | Manual mark submitted + optional `externalRef` |
| POST | `/compliance/filings/{id}/archive` | implemented | |
| GET | `/compliance/filings/{id}/download` | implemented | Streams package artifact |
| GET | `/compliance/workspace/summary` | implemented | COMP-11 audit dashboard; entitlement `driver_compliance` |
| GET | `/compliance/workspace/expiring` | implemented | Expiring-doc rollup by branch; `?days=` `?branchId=` |
| GET | `/compliance/workspace/drivers/{id}/qualification-file` | implemented | Driver qualification file assembly |
| GET | `/compliance/workspace/inspection-readiness` | implemented | Inspection readiness checklist; optional `?vehicleId=` |
| GET/POST | `/webhooks` | implemented | |
| GET/PATCH/DELETE | `/webhooks/{id}` | implemented | |
| GET | `/webhooks/{id}/deliveries` | implemented | Delivery attempts; worker POSTs pending rows |
| POST | `/webhooks/{id}/deliveries/{deliveryId}/retry` | implemented | Reset failed delivery to pending (COMP-06) |
| GET | `/integrations/hub/summary` | implemented | Integration hub KPIs; entitlement `api_keys` (COMP-06) |
| GET | `/integrations/api-key-templates` | implemented | Scoped API key presets (COMP-06) |
| GET | `/integrations/hub/partner-guide` | implemented | In-product partner onboarding doc (COMP-06) |
| GET | `/integrations/hub/import-jobs` | implemented | Unified import history (fuel + audit CSV imports) (COMP-06) |
| GET/POST | `/device-models` | implemented | O9: capability flags, certifications, protocol notes, compatibility rules; depth write needs `hardware_catalog` |
| PATCH/DELETE | `/device-models/{id}` | implemented | `catalogDepth: true` applies depth fields (entitlement) |
| GET/POST | `/firmware` | implemented | |
| GET/POST | `/ota/campaigns` | implemented | Campaign rows in Postgres; seeds device list |
| GET | `/ota/campaigns/{id}` | implemented | |
| GET | `/ota/campaigns/{id}/devices` | implemented | Per-device rows; ack via commandResult / firmware hint / timeout |
| POST | `/ota/campaigns/{id}/start` | implemented | Entitlement `ota`; Traccar push → `sent`/`failed`; progress from ack |
| POST | `/ota/campaigns/{id}/pause` | implemented | Stops enqueue; does not recall in-flight |
| POST | `/ota/campaigns/{id}/resume` | implemented | Re-queues pending/failed via Traccar |
| POST | `/ota/campaigns/{id}/cancel` | implemented | Cancels remaining non-terminal device rows |
| POST | `/ota/campaigns/{id}/retry-failed` | implemented | Reset failed → pending + Traccar re-queue |
| POST | `/ota/campaigns/{id}/duplicate` | implemented | Clones campaign + device seed |
| GET/POST | `/users` | implemented | Org users table |
| PATCH | `/users/{id}` | implemented | |
| GET/POST | `/api-keys` | implemented | Secret hashed; `X-Api-Key` / Bearer `ost_…` auth |
| POST | `/api-keys/{id}/rotate` | implemented | |
| POST | `/api-keys/{id}/revoke` | implemented | |
| GET | `/audit` | implemented | Includes live mutation rows (`occurred_at`) |
| GET | `/notifications` | implemented | In-app inbox |
| GET | `/notifications/unread-count` | implemented | Topbar badge |
| POST | `/notifications/{id}/read` | implemented | |
| POST | `/notifications/read-all` | implemented | |
| PATCH | `/auth/me/notification-prefs` | implemented | Email/SMS/webpush prefs (I11, IPC W8) |
| POST | `/auth/me/web-push` | implemented | Upsert browser Push subscription (IPC W8) |
| DELETE | `/auth/me/web-push` | implemented | Unregister by endpoint, or all if omitted (IPC W8) |
| GET/POST | `/feature-flags` | implemented | |
| PATCH/DELETE | `/feature-flags/{id}` | implemented | |
| GET/POST | `/gdpr/requests` | implemented | Worker completes/holds; export stores artifact (I14) |
| GET | `/orgs` | implemented | Orgs the user can access (includes branding fields + `currency` when set) |
| PATCH | `/orgs` | implemented | Admin; name always; optional `currency` (ISO 4217); optional `mfaRequired` (IPC W2); `updateBranding` + header/footer needs `org_branding` |
| PUT/DELETE | `/orgs/logo` | implemented | Admin + `org_branding`; jpeg/png/webp |
| GET | `/orgs/logo` | implemented | Authenticated tenant member; inline image |
| GET/POST | `/saved-views` | implemented | O10; user list presets; requires `saved_views`; `?view=` required on list |
| PATCH/DELETE | `/saved-views/{id}` | implemented | Own presets only; cross-user → 404 |
| DELETE | `/vehicles/{id}`, `/drivers/{id}`, `/fleets/{id}`, `/devices/{id}`, `/work-orders/{id}` | implemented | O11 soft-delete |
| DELETE | `/assets/{id}`, `/sites/{id}`, `/geofences/{id}` | implemented | Soft-delete (was hard) |
| POST | `/{entity}/{id}/restore` | implemented | Admin + `data_governance`; vehicles/drivers/fleets/devices/assets/sites/geofences/work-orders |
| GET/PATCH | `/retention-settings` | implemented | Admin + `data_governance`; `retentionDays` + `legalHold` |
| POST | `/orgs/offboard` | implemented | Admin+GDPR; queues tenant erase (`tenant:{id}`) |
| GET | `/gdpr/requests/{id}/download` | implemented | Completed export artifact stream (I14) |
| GET | `/billing/subscription` | implemented | Plan + entitlements + period/checkout flags + trialEndsAt/trialDaysLeft (IPC W10) + limits/usage (COMP-05a) |
| POST | `/billing/checkout-session` | implemented | Stripe Checkout when configured (I14) |
| POST | `/billing/portal-session` | implemented | Stripe Customer Portal (I14) |
| PATCH | `/billing/plan` | implemented | Admin manual plan; optional `status=trialing` + `trialEndsAt` (I14 / IPC W10) |
| POST | `/billing/stripe/webhook` | implemented | Signature-verified plan/trial sync (I14 / IPC W10) |
| GET | `/auth/sso/discover` | implemented | Public email-domain SSO lookup; hard-gated on `sso` plan |
| POST | `/auth/sso/start` | implemented | OIDC authorize URL + signed state; requires `sso` |
| POST | `/auth/sso/callback` | implemented | Code/id_token → Ostoul JWT; requires `sso` |
| GET/POST | `/sso/connections` | implemented | CRUD (+ clientId/secret/redirectUri) |
| PATCH/DELETE | `/sso/connections/{id}` | implemented | |
| POST | `/sso/connections/{id}/test` | implemented | Probes IdP metadata URL (not full login) |
| POST | `/sso/connections/{id}/sync` | implemented | Email-domain reconcile into org_users (not SCIM) |
| POST | `/sso/connections/{id}/scim-token` | implemented | Rotate SCIM bearer (secret once) |
| GET/POST | `/scim/v2/Users` | implemented | SCIM Bearer `scim_…` |
| GET/PUT/PATCH/DELETE | `/scim/v2/Users/{id}` | implemented | DELETE soft-deactivates |
| POST | `/exports` | implemented | Queues `export_jobs` row; capability `exports.create` (COMP-12) |
| GET | `/exports/{id}` | implemented | Status + downloadUrl when ready; `exports.download` for custom roles |
| GET | `/exports/{id}/download` | implemented | Streams rendered CSV/JSON; `exports.download` for custom roles |
| GET | `/admin/dlq` | implemented | Admin-only; list `event_dlq` (`?status=&limit=`) |
| POST | `/admin/dlq/{id}/replay` | implemented | Re-queue to outbox + clear idempotency |
| GET | `/admin/dlq/{id}/discard` | implemented | Mark discarded |
| — | `/metrics` | private | Served on `OSTOUL_METRICS_ADDR` only (not public API mux) |
| — | OpenTelemetry traces | ops | OTLP/HTTP when `OSTOUL_OTEL_ENDPOINT` set (api/worker/ingest-http); off when unset (IPC W11 / D11). No new public routes. |

## Dispatch / daily ops (`/api/v1`)

| Method | Path | Status | Notes |
|--------|------|--------|-------|
| GET/POST | `/jobs` | implemented | Entitlement `dispatch`; list/create jobs; optional requiredPayloadKg / requiredLicenseClass |
| GET/PATCH | `/jobs/{id}` | implemented | |
| GET | `/jobs/{id}/route` | implemented | OSRM free-flow geometry when `OSTOUL_OSRM_URL` set; COMP-10 intel: `etaSource`/`freeFlow`/`options` (`?etaMode=free_flow\|traffic` — traffic unavailable until provider ADR), restrictions (weight/truck + bridge unavailable), multi-depot hints, profitability when `routeCostPerKm`/quoted revenue set; empty `geometry` on fallback |
| POST | `/jobs/{id}/optimize` | implemented | Suggest stop order via OSRM `/table` (≤12); optional `apply=true`; 503 when routing off |
| POST | `/jobs/{id}/optimize/apply` | implemented | Apply suggested order via `ReorderStops`; optional `Idempotency-Key` |
| POST | `/jobs/{id}/assign` | implemented | Gates → 409 + blockers (incl. capacity/licence O8) |
| POST | `/jobs/{id}/status` | implemented | Optional `failureReasonCode` when failing; optional `Idempotency-Key` (web always sends; IPC W9) |
| GET/POST | `/dispatch/templates` | implemented | Entitlement `dispatch_ops` (Pro+); materialize via CreateJob |
| PATCH/DELETE | `/dispatch/templates/{id}` | implemented | |
| POST | `/dispatch/templates/{id}/materialize` | implemented | Emits existing `job.created` |
| GET/POST | `/dispatch/schedules` | implemented | Recurring; API hourly ticker |
| PATCH/DELETE | `/dispatch/schedules/{id}` | implemented | |
| GET/POST | `/dispatch/failure-reasons` | implemented | Failure-reason catalog |
| PATCH/DELETE | `/dispatch/failure-reasons/{id}` | implemented | |
| POST | `/dispatch/jobs/import` | implemented | CSV → CreateJob per row |
| GET/PATCH | `/dispatch/settings` | implemented | OSRM R6 detour policy + COMP-10 `routeCostPerKm` (0 = profitability cost unavailable) |
| GET | `/jobs/{id}/timeline` | implemented | |
| POST | `/jobs/{id}/stops` | implemented | |
| PUT | `/jobs/{id}/stops/order` | implemented | |
| PATCH/DELETE | `/jobs/{id}/stops/{stopId}` | implemented | |
| POST | `/jobs/{id}/stops/{stopId}/arrive\|complete\|skip` | implemented | Delivery complete requires POD |
| POST | `/jobs/{id}/stops/{stopId}/pod` | implemented | Multipart POD |
| GET | `/jobs/pods/{podId}/{kind}` | implemented | photo\|signature stream |
| GET | `/drivers/me/jobs` | implemented | Entitlement `dispatch`; driver-linked via `users.driver_id` |
| GET | `/ops/exceptions` | implemented | Exception board (COMP-02 Slice C: fuel anomalies; COMP-03 Slice C: hardware-health rows with `hardware_*` kinds) |
| GET | `/reliability/summary` | implemented | Fleet health counts + `openSupportTickets` when entitled `support`; entitlement `reliability` (COMP-03) |
| GET | `/reliability/vehicles` | implemented | Vehicle health list; filter `presence`; VCS diags + `diagUpdatedAt` |
| GET | `/reliability/vehicles/{id}` | implemented | Vehicle health detail + recommendations |
| GET | `/reliability/vehicles/{id}/ops-context` | implemented | Vehicle health + open tickets + active installs + warranty/RMA hints + suggested actions; entitlement `reliability` (COMP-03) |
| POST | `/reliability/vehicles/{id}/support-ticket` | implemented | Create support ticket from health snapshot; write role; entitlements `reliability` + `support` (COMP-03 Slice B) |
| GET | `/reliability/vehicles/{id}/timeline` | implemented | Diagnostic events (`presence_*`); optional `limit` |
| POST | `/jobs/{id}/tracking-links` | implemented | Create public tracking link; entitlement `tracking_links`; merges tenant portal defaults when body omits fields (COMP-13) |
| GET | `/jobs/{id}/tracking-links` | implemented | List tracking links |
| POST | `/tracking-links/{id}/revoke` | implemented | Revoke tracking link |
| GET | `/tracking-links/analytics` | implemented | Tenant share-open rollup `?days=7\|30`; entitlement `tracking_links` (COMP-13) |
| GET | `/tracking-links/by-job/{id}/analytics` | implemented | Per-job link open stats; entitlement `tracking_links` (COMP-13) |
| GET/PATCH | `/portal/settings` | implemented | Tenant portal defaults (locale, visibility, field flags); GET Viewer+ / PATCH Admin; entitlement `tracking_links` (COMP-13) |
| GET | `/public/track/{token}` | implemented | Public job tracking (no auth); optional branding; `localeDefault` + field visibility from portal settings; optional snapped `routeGeometry` when OSRM on (free-flow; TTL-cached; omit on OSRM off/failure — never 5xx) |
| GET | `/public/track/{token}/pod/{kind}` | implemented | Public POD photo\|signature |
| GET | `/public/track/{token}/logo` | implemented | Public org logo for active tracking token (FS2 branding) |
| GET | `/cold-chain/reports/compliance` | implemented | CSV excursion + calibration export; entitlement `cold_chain` (O13 CC4) |
| GET | `/construction/assets` | implemented | List construction assets; entitlement `construction` (O13 CX1) |
| GET/PATCH | `/construction/assets/{vehicleId}` | implemented | Asset hour-meter metadata; entitlement `construction` (O13 CX1) |
| GET | `/construction/hours` | implemented | Daily engine-hour ledger; entitlement `construction` (O13 CX1) |
| GET | `/construction/reports/utilization` | implemented | Per-vehicle hour totals; optional `siteId`; entitlement `construction` (O13 CX1/CX2) |
| GET/POST | `/construction/worksites` | implemented | Worksite CRUD list/create; entitlement `construction` (O13 CX2) |
| GET/PATCH | `/construction/worksites/{id}` | implemented | Worksite get/patch; entitlement `construction` (O13 CX2) |
| GET/POST | `/construction/assignments` | implemented | Asset↔worksite assignments; entitlement `construction` (O13 CX2) |
| GET | `/construction/movement-events` | implemented | After-hours / unauthorized-exit cases; entitlement `construction` (O13 CX2) |
| POST | `/construction/movement-events/{id}/ack` | implemented | Ack movement event; entitlement `construction` (O13 CX2) |
| GET/POST | `/field-service/presets` | implemented | Preset list/create; entitlement `field_service` (O13 FS1) |
| GET/PATCH | `/field-service/presets/{id}` | implemented | Preset get/patch; entitlement `field_service` (O13 FS1) |
| POST | `/field-service/jobs` | implemented | Create core job + `field_service_job_ext` from preset; entitlement `field_service` (O13 FS1) |
| GET | `/field-service/board` | implemented | Board by date/branchId/status/priority; optional sla filter; entitlement `field_service` (O13 FS1–FS2) |
| POST | `/field-service/jobs/{id}/tracking-link` | implemented | Customer tracking link with FS defaults; entitlement `field_service` (O13 FS2) |
| GET | `/field-service/jobs/{id}/proof-pack` | implemented | ZIP (or `format=pdf`) POD + photos; optional `templateId`; entitlement `field_service` (O13 FS2 / COMP-13) |
| GET/POST | `/field-service/proof-pack-templates` | implemented | Proof pack template list/create; entitlement `field_service` (COMP-13) |
| PATCH/DELETE | `/field-service/proof-pack-templates/{id}` | implemented | Template update/delete; entitlement `field_service` (COMP-13) |
| GET | `/field-service/reports/sla` | implemented | SLA outcomes `?from=&to=`; entitlement `field_service` (O13 FS3) |
| GET/POST | `/waste/contracts` | implemented | Municipal contracts list/create; entitlement `waste` (O13 WM1) |
| GET/PATCH | `/waste/contracts/{id}` | implemented | Contract get/patch; entitlement `waste` (O13 WM1) |
| GET/POST | `/waste/routes` | implemented | Collection routes list/create (`?contractId=&active=`); entitlement `waste` (O13 WM1) |
| GET/PATCH | `/waste/routes/{id}` | implemented | Route get/patch; entitlement `waste` (O13 WM1) |
| GET/POST | `/waste/routes/{id}/stops` | implemented | Ordered stops; map pin and/or geofence + radius; entitlement `waste` (O13 WM1) |
| POST | `/waste/routes/{id}/reorder-stops` | implemented | Full `stopIds` reorder; entitlement `waste` (O13 WM1) |
| PATCH/DELETE | `/waste/stops/{id}` | implemented | Stop relocate/edit/delete for map editor; entitlement `waste` (O13 WM1) |
| POST | `/waste/runs/generate` | implemented | Generate runs for date (+ optional routeIds) from weekday mask; entitlement `waste` (O13 WM2) |
| GET | `/waste/runs` | implemented | List runs `?date=&status=&routeId=`; entitlement `waste` (O13 WM2) |
| GET/PATCH | `/waste/runs/{id}` | implemented | Get/patch assign (vehicle/driver) or cancel; entitlement `waste` (O13 WM2) |
| POST | `/waste/runs/{id}/start` | implemented | scheduled → in_progress; event `waste.run_started`; entitlement `waste` (O13 WM2) |
| POST | `/waste/runs/{id}/complete` | implemented | in_progress → completed; pending → `waste_misses` + alerts; events `waste.run_completed` / `waste.stop_missed` / `waste.route_incomplete`; entitlement `waste` (O13 WM2–WM3) |
| GET | `/waste/runs/{id}/progress` | implemented | Stop snapshot + pending/serviced/skipped counts; entitlement `waste` (O13 WM2) |
| POST | `/waste/runs/{id}/stops/{stopId}/service` | implemented | Driver confirm (default) or dwell verify → serviced; optional multipart `photo` evidence; event `waste.stop_serviced`; entitlement `waste` (O13 WM3–WM4) |
| POST | `/waste/runs/{id}/stops/{stopId}/skip` | implemented | Intentional skip (not a miss); entitlement `waste` (O13 WM3) |
| GET | `/waste/misses` | implemented | List misses `?date=&routeId=&runId=&contractId=`; entitlement `waste` (O13 WM3) |
| GET | `/waste/runs/{id}/stops/{stopId}/evidence` | implemented | Download serviced-stop evidence photo; entitlement `waste` (O13 WM4) |
| GET | `/waste/reports/completion` | implemented | Contract completion JSON/CSV/PDF `?contractId=&from=&to=&format=`; entitlement `waste` (O13 WM4) |
| GET | `/onboarding` | implemented | Guided checklist; entitlement `onboarding` |
| GET | `/onboarding/summary` | implemented | Funnel metrics `{ completed, dismissed, pending, blocked, total, percentComplete, updatedAt }` (COMP-05a) |
| POST | `/onboarding/steps/{id}/complete` | implemented | |
| POST | `/onboarding/steps/{id}/dismiss` | implemented | Optional steps only |
| GET | `/onboarding/templates/{vehicles\|drivers}` | implemented | CSV import template |
| POST | `/onboarding/import/{vehicles\|drivers}` | implemented | Raw or multipart CSV import |
| GET/POST | `/report-schedules` | implemented | Executive + `maintenance_monthly` schedules; recipients `{email,locale?,includePdf?}` (legacy string emails OK); entitlement `scheduled_reports` |
| POST | `/report-schedules/preview` | implemented | HTML preview `{locale,cadence?,template?,from?,to?}`; optional period override matches hub range; else cadence window |
| DELETE | `/report-schedules/{id}` | implemented | |
| POST | `/report-schedules/{id}/run` | implemented | Force run |
| GET | `/report-runs` | implemented | |
| GET | `/report-runs/{id}/html` | implemented | |
| GET | `/fuel/analytics/summary` | implemented | L/100km + cost/km; entitlement `fuel_analytics` |
| GET | `/analytics/maintenance-costs` | implemented | Monthly maintenance rollup (parts/labour/total/work-order count); entitlement `analytics` or `maintenance_depth` (COMP-01 Slice D) |
| GET | `/fuel/analytics/by-vehicle` | implemented | |
| GET | `/fuel/probe/series` | implemented | Tank % buckets from positions + VCS current; entitlement `fuel_analytics` (IPC W7) |
| GET | `/fuel/reconciliation/transactions` | implemented | List applied fuel-card transactions with reconciliation status; entitlement `fuel_analytics` (COMP-02 Slice A) |
| GET | `/fuel/reconciliation/summary` | implemented | Dashboard counts/cost by reconciliation status + idle cost attribution; entitlement `fuel_analytics` (COMP-02 Slice B+D) |
| POST | `/fuel/reconciliation/detect` | implemented | Scan positions for probe-jump fill events and auto-match; write role; entitlement `fuel_analytics` (COMP-02 Slice B) |
| POST | `/fuel/reconciliation/transactions/{id}/match` | implemented | Manually match a transaction to a fill event; write role; entitlement `fuel_analytics` (COMP-02 Slice B) |
| POST | `/fuel/reconciliation/transactions/{id}/dismiss` | implemented | Dismiss a transaction with optional note; write role; entitlement `fuel_analytics` (COMP-02 Slice B) |
| GET | `/fuel/fraud/exceptions` | implemented | Fraud exception queue over imported txns + telematics match score / heuristic flags; entitlement `fuel_analytics` (COMP-09) |
| GET | `/fuel/fraud/summary` | implemented | Open fraud exception counts by risk/flag; entitlement `fuel_analytics` (COMP-09) |
| POST | `/fuel/fraud/exceptions/{id}/resolve` | implemented | Resolve fraud exception with optional note; write role; entitlement `fuel_analytics` (COMP-09) |
| GET | `/fuel/fraud/policies` | implemented | Tenant spend / card-auth heuristic policy; entitlement `fuel_analytics` (COMP-09) |
| PUT | `/fuel/fraud/policies` | implemented | Upsert spend policy; write role; entitlement `fuel_analytics` (COMP-09) |
| GET | `/cold-chain/live` | implemented | VCS temp/humidity/door/engine_hours snapshot; entitlement `cold_chain` (O13 CC0) |
| GET | `/cold-chain/series` | implemented | Temp/humidity buckets + doorIntervals + excursion overlays; entitlement `cold_chain` (O13 CC0/CC2) |
| GET/POST | `/cold-chain/channels` | implemented | Channel CRUD; entitlement `cold_chain` (O13 CC1) |
| PATCH | `/cold-chain/channels/{id}` | implemented | |
| GET/PUT | `/cold-chain/thresholds` | implemented | Upsert min/max + duration; query `channelId` on GET |
| GET | `/cold-chain/excursions` | implemented | List forming/open/closed |
| POST | `/cold-chain/excursions/{id}/ack` | implemented | Ack open/closed excursion |
| GET/POST | `/cold-chain/shipment-profiles` | implemented | Setpoint templates / job-linked profiles; entitlement `cold_chain` (O13 CC3) |
| POST | `/jobs/{id}/cold-chain-profile` | implemented | Link template (copy) or create+link profile to job; audit `coldchain.job_profile.link` |
| GET | `/jobs/{id}/cold-chain` | implemented | Job strip: linked profile + excursions for job window/vehicle |
| GET/POST | `/cold-chain/calibrations` | implemented | Calibration register; optional multipart `certificate`; entitlement `cold_chain` (O13 CC4) |
| PATCH | `/cold-chain/calibrations/{id}` | implemented | |
| GET | `/cold-chain/calibrations/{id}/certificate` | implemented | Download stored certificate |
| GET | `/cold-chain/reports/compliance` | implemented | JSON preview or `format=csv`; persists export audit + excursion evidence rows on CSV |
| GET | `/fuel/imports/template` | implemented | Morocco fuel-card CSV template |
| GET/POST | `/fuel/imports` | implemented | List / multipart CSV import (`dryRun`, `mappingId`) |
| GET | `/fuel/imports/{id}` | implemented | Import detail |
| GET/POST | `/fuel/supplier-mappings` | implemented | Supplier column maps |
| GET/PATCH/DELETE | `/fuel/supplier-mappings/{id}` | implemented | |
| GET | `/installations` | implemented | Install sessions list; filters `status`, `deviceId`, `vehicleId`; entitlement `install_workflow` |
| POST | `/installations` | implemented | Create draft session `{deviceId,vehicleId?}` |
| GET | `/installations/{id}` | implemented | Session + checklist + live signals |
| POST | `/installations/{id}/start` | implemented | draft → in_progress |
| PATCH | `/installations/{id}/steps/{step}` | implemented | Confirm/manual step; assign calls devices.Assign |
| POST | `/installations/{id}/refresh-signals` | implemented | Auto-pass signal steps from VCS |
| POST | `/installations/{id}/photos` | implemented | Multipart `photo` evidence |
| POST | `/installations/{id}/complete` | implemented | `{result:passed\|failed}` + HTML report |
| GET | `/installations/{id}/report` | implemented | Streams HTML install report |
| GET/POST | `/hardware-stock/items` | implemented | Hardware units at a **site**; entitlement `hardware_stock` (Pro+). POST without `deviceId` find-or-provisions device by IMEI |
| GET/PATCH | `/hardware-stock/items/{id}` | implemented | Not client inventory |
| POST | `/hardware-stock/items/{id}/reserve` | implemented | Audited transition |
| POST | `/hardware-stock/items/{id}/assign` | implemented | May call `devices.Assign` |
| POST | `/hardware-stock/items/{id}/return` | implemented | |
| POST | `/hardware-stock/items/{id}/retire` | implemented | Terminal |
| GET/POST | `/hardware-stock/sims` | implemented | SIM stock at a site |
| GET/PATCH | `/hardware-stock/sims/{id}` | implemented | |
| POST | `/hardware-stock/sims/{id}/reserve\|assign\|return\|retire` | implemented | Audited transitions |
| GET | `/hardware-stock/summary` | implemented | Counts by site/status |
| GET | `/hardware-lifecycle/summary` | implemented | Tenant rollup `?days=7\|30`; entitlement `hardware_stock` (COMP-14) |
| GET | `/hardware-lifecycle/devices/{id}` | implemented | Per-device stage + timeline |
| GET | `/hardware-lifecycle/sim-alerts` | implemented | SIM connectivity heuristics `?kind=&agingDays=` |
| GET/POST | `/hardware-lifecycle/accessories` | implemented | Accessory registry CRUD |
| PATCH/DELETE | `/hardware-lifecycle/accessories/{id}` | implemented | Update / soft-remove |
| GET/POST | `/warranties` | implemented | Entitlement `warranty` (Pro+) |
| GET/PATCH | `/warranties/{id}` | implemented | |
| GET/POST | `/rma` | implemented | RMA cases |
| GET/PATCH | `/rma/{id}` | implemented | |
| POST | `/rma/{id}/approve\|reject\|replace\|close` | implemented | Replace uses devices.Assign/Unassign |
| GET/POST | `/support/tickets` | implemented | List filters `status`, `severity`, `vehicleId`; entitlement `support` (Pro+) |
| GET/PATCH | `/support/tickets/{id}` | implemented | |
| GET/POST | `/support/tickets/{id}/notes` | implemented | Internal notes |
| POST | `/support/tickets/{id}/resolve\|close` | implemented | Optional SMTP notify |
| GET/POST | `/rental/customers` | implemented | Entitlement `rental` (Pro+); O12 R1 |
| GET/PATCH | `/rental/customers/{id}` | implemented | |
| GET/POST | `/rental/rate-plans` | implemented | |
| GET/PATCH | `/rental/rate-plans/{id}` | implemented | |
| GET/POST | `/rental/agreements` | implemented | Status machine; draft create |
| GET/PATCH | `/rental/agreements/{id}` | implemented | Patch draft/reserved only |
| POST | `/rental/agreements/{id}/reserve\|activate\|cancel\|close` | implemented | Reserve creates vehicle block; conflict → 409 |
| POST | `/rental/agreements/{id}/checkout` | implemented | R2; reserved/active → active; emits `rental.checked_out` |
| GET | `/rental/agreements/{id}/checkout` | implemented | |
| POST | `/rental/agreements/{id}/return` | implemented | active → returned; `damageStatus`/`damageNotes`; emits `rental.returned` |
| GET | `/rental/agreements/{id}/return` | implemented | |
| POST | `/rental/agreements/{id}/return/photos` | implemented | Multipart `file`; returns `{key}` before return or appends (max 8) |
| GET | `/rental/agreements/{id}/return/photos/{idx}` | implemented | Stream return photo by index |
| POST | `/rental/agreements/{id}/renter-review` | implemented | Once per returned/closed agreement; emits `rental.renter_reviewed` |
| GET | `/rental/agreements/{id}/renter-review` | implemented | Hidden reviews 404 for non-admin |
| GET | `/rental/customers/{id}/history` | implemented | Aggregates + recent agreements/reviews |
| GET | `/rental/customers/{id}/reviews` | implemented | Paginated via `limit` |
| POST | `/rental/renter-reviews/{id}/flags` | implemented | Write; emits `rental.renter_review_flagged` |
| GET | `/rental/renter-reviews/flags` | implemented | Admin; `?status=` |
| POST | `/rental/renter-reviews/flags/{id}/resolve` | implemented | Admin |
| POST | `/rental/renter-reviews/{id}/visibility` | implemented | Admin hide/unhide |
| POST | `/rental/agreements/{id}/extend` | implemented | Extend endAt + block; conflict → 409 |
| GET/POST | `/rental/agreements/{id}/damage` | implemented | Checklist + cost lines; emits `rental.damage_reported` |
| GET | `/rental/agreements/{id}/breaches` | implemented | R3 limit breaches (mileage / geofence / region / overdue) |
| PUT | `/rental/agreements/{id}/limits` | implemented | Mileage cap, overdue grace, allowed geofence set |
| GET | `/rental/agreements/{id}/geofences` | implemented | Allowed geofence IDs (D10 region = geofence set) |
| GET | `/rental/agreements/{id}/charges` | implemented | R4 draft charge lines; `?format=csv` (D8 — no Stripe) |
| POST | `/rental/agreements/{id}/charges/recompute` | implemented | Base + excess km + overtime + damage; meters trips since checkout |
| POST | `/rental/agreements/{id}/stolen` | implemented | R5; active → stolen; emits `rental.stolen_declared` + alert `rental_stolen`; optional `requestImmobilize` links immobilize request (speed/capability 409 → skipped reason) |
| GET | `/rental/stolen` | implemented | Stolen cases list (`status`, `agreementId`, `limit`) |
| GET | `/rental/stolen/{id}` | implemented | Stolen case detail |
| POST | `/rental/stolen/{id}/resolve` | implemented | Resolve case; agreement → closed (default) or active |
| POST | `/rental/stolen/{id}/immobilize` | implemented | Create + link immobilize request for open case (speed/capability gated) |
| GET | `/rental/overdue` | implemented | Active agreements past endAt + grace |
| GET | `/rental/reports/utilization` | implemented | `?from=&to=` RFC3339; optional `branchId`, `vehicleId`, `format=csv` |
| GET | `/rental/availability` | implemented | `?from=&to=` RFC3339; optional `branchId`, `vehicleId`; enriches customer/agreement when linked |
| POST | `/rental/blocks` | implemented | Manual `maintenance`/`blocked` window (conflict-checked) |
| GET | `/rental/blocks/{id}` | implemented | |
| PATCH | `/rental/blocks/{id}` | implemented | Manual blocks only; agreement-linked blocks use agreement lifecycle |
| DELETE | `/rental/blocks/{id}` | implemented | Manual blocks only |
| GET/POST | `/school/students` | implemented | Entitlement `school_transport` (Pro+); O12 S1 |
| GET/PATCH | `/school/students/{id}` | implemented | |
| GET/POST | `/school/students/{id}/guardians` | implemented | Link guardian; list links |
| DELETE | `/school/students/{id}/guardians/{guardianId}` | implemented | Unlink |
| GET/POST | `/school/guardians` | implemented | |
| GET/PATCH | `/school/guardians/{id}` | implemented | |
| POST | `/school/guardians/{id}/invite` | implemented | O12 S2b/S5; email magic-link for Parent app (D1); returns `inviteUrl` + `deepLink` + stamps `lastInvitedAt` |
| GET/POST | `/school/routes` | implemented | |
| GET/PATCH | `/school/routes/{id}` | implemented | |
| GET | `/school/routes/{id}/route` | implemented | OSRM free-flow corridor from ordered stops when `OSTOUL_OSRM_URL` set; empty `geometry` on fallback |
| GET/POST | `/school/routes/{id}/stops` | implemented | Ordered stops |
| PUT | `/school/routes/{id}/stops/reorder` | implemented | Full stop id list |
| GET/PATCH/DELETE | `/school/stops/{id}` | implemented | Map coords + metadata; delete rejects run refs |
| GET/PUT | `/school/stops/{id}/passengers` | implemented | Expected student ids |
| GET/POST | `/school/assignments` | implemented | Route + vehicle + driver |
| GET/PATCH | `/school/assignments/{id}` | implemented | |
| GET/PATCH | `/school/settings` | implemented | `position_source` default hybrid (D3); autoBoard default false (D4); S4 safety: `corridorRadiusM` (200), `arrivalImminentM` (500), `notifyParentOnDeviation`; ostoul-web Transport settings |
| GET | `/school/safety` | implemented | O12 S4; active school safety alerts (`school_sos`, `school_missed_pickup`, `school_route_deviation`, optional `school_run_late`); ops board |
| GET/POST | `/school/calendar-exceptions` | implemented | O12 S5; holidays (`no_service`) / alt routes; materialize respects exceptions |
| GET/PATCH/DELETE | `/school/calendar-exceptions/{id}` | implemented | |
| GET | `/school/reports/attendance` | implemented | O12 S5; `?from=&to=` YYYY-MM-DD; optional `routeId`, `studentId`, `format=csv` |
| GET | `/school/reports/on-time` | implemented | O12 S5; stop arrival vs window; optional `routeId`, `format=csv` |
| POST | `/school/runs/materialize` | implemented | O12 S2/S5; instantiate runs from active assignments for date (default today UTC); skips `no_service` exceptions; applies `alt_route`; idempotent per assignment+date |
| GET | `/school/runs` | implemented | `?date=` (default today); optional status/routeId/driverId/vehicleId |
| GET/PATCH | `/school/runs/{id}` | implemented | Ops monitor; patch status/notes; emits `school.run_started` / `school.run_completed` when applicable |
| GET | `/school/runs/{id}/board` | implemented | O12 S3; admin/ops run board (stops + attendance); same shape as driver board |
| GET | `/school/driver/me` | implemented | Driver JWT + `driver_id`; positionSource (tenant + optional per-vehicle override) + phoneTrackingEligible |
| GET | `/school/driver/runs/today` | implemented | Driver-scoped runs for date |
| GET | `/school/driver/runs/{id}` | implemented | Driver-scoped; 403 if not assigned |
| GET | `/school/driver/runs/{id}/board` | implemented | Ordered stops + students + attendance; medical omitted unless policy |
| POST | `/school/driver/runs/{id}/start\|complete` | implemented | Emits `school.run_started` / `school.run_completed` |
| POST | `/school/driver/runs/{id}/stops/{stopId}/arrive\|depart` | implemented | Emits `school.stop_arrived` / `school.stop_departed` |
| POST | `/school/driver/runs/{id}/attendance` | implemented | board/alight/absent/no_show; optional idempotencyKey |
| POST | `/school/driver/runs/{id}/attendance/batch` | implemented | Offline catch-up |
| POST | `/school/driver/runs/{id}/sos` | implemented | Alert `school_sos` + event `school.sos` (D7 driver-app only; no Traccar dual-write) |
| POST | `/school/driver/runs/{id}/positions` | implemented | O12 S3b; phone GPS → Pipeline; virtual `devices.kind=mobile_driver` IMEI `MOBILE-{vehicleId}`; `position_source` tracker→409 / phone allow / hybrid prefer fresher tracker; idempotencyKey → Position.ID; attrs `source=mobile_driver` |
| POST | `/school/driver/push-tokens` | implemented | O12 S2b / M0; FCM/APNs register (`ostoul_driver`, subject = org user id); send when FCM/APNs env set |
| DELETE | `/school/driver/push-tokens/{id}` | implemented | Unregister driver push token |
| POST | `/school/parent/auth/magic-link/request` | implemented | O12 S2b; email magic-link (D1); always 202 (no enumeration); rate-limited |
| POST | `/school/parent/auth/magic-link/verify` | implemented | Returns parent JWT (`aud=school_parent`) + refresh; requires `school_transport` |
| GET | `/school/parent/me` | implemented | O12 S3; guardian + linked students + preferences |
| PATCH | `/school/parent/me/preferences` | implemented | Quiet hours + channel/event opt-ins |
| GET | `/school/parent/students` | implemented | Linked children only (display fields) |
| GET | `/school/parent/students/{id}/today` | implemented | Today's run/stop/attendance snapshot; 404 if unlinked |
| GET | `/school/parent/students/{id}/live` | implemented | Poll primary (D9); snapped VCS location + road distance/ETA to child's stop when OSRM on (`etaSource`); haversine fallback |
| GET | `/school/parent/students/{id}/live/stream` | implemented | SSE `event: live`; temporary `?access_token=` for EventSource (school mobile follow-up) |
| GET | `/school/parent/students/{id}/attendance` | implemented | History `?from=&to=`; linked student only |
| POST | `/school/parent/push-tokens` | implemented | Parent JWT; register (`school_parent`); send when FCM/APNs env set |
| DELETE | `/school/parent/push-tokens/{id}` | implemented | Unregister parent push token |
| GET/POST | `/school/students/{id}/share-links` | implemented | Parent-without-app share links (create returns token once) |
| POST | `/school/share-links/{id}/revoke` | implemented | Revoke share link |
| GET | `/public/school/share/{token}` | implemented | Public privacy-safe live; rate-limited; anti-enumeration 404 |
| GET/POST | `/immobilize/requests` | implemented | Entitlement `immobilize` (Enterprise); create → `pending_approval`; fine-grained `immobilize.request` (COMP-12); 409 `meta.reason=unsafe_to_immobilize` when speedKmh>0; 409 `device_not_capable` without `capImmobilize` |
| GET | `/immobilize/requests/{id}` | implemented | |
| POST | `/immobilize/requests/{id}/approve\|reject\|restore` | implemented | Approve/reject need `immobilize.approve`; restore needs `immobilize.restore` (built-in Admin only / custom keys); speed gate + live Traccar path (R5) |
| GET/PATCH | `/immobilize/policy` | implemented | Two-person + school_allowed; patch needs `immobilize.policy` |
| GET/POST | `/branches` | implemented | Entitlement `branches` (Enterprise); Admin write; optional WGS84 `lat`/`lng` depot coords |
| GET/PATCH/DELETE | `/branches/{id}` | implemented | Patch may set `lat`/`lng` pair |
| GET | `/branches/{id}/return-eta` | implemented | `?vehicleId=` → free-flow vehicle→depot ETA (`etaSource` osrm\|haversine, `freeFlow: true`); requires branch coords + live position |
| GET/PUT | `/branches/{id}/members` | implemented | Replace membership set |
| GET | `/me/branches` | implemented | Caller's branch ids |
| GET | `/permissions` | implemented | Permission catalog (includes COMP-12 `exports.*` / `immobilize.*`); entitlement `custom_roles` |
| GET/POST | `/roles` | implemented | Custom roles (Enterprise) |
| GET/PATCH/DELETE | `/roles/{id}` | implemented | |
| GET/POST | `/governance/break-glass` | implemented | Tenant-scoped elevation grants; Admin + `custom_roles` (COMP-12) |
| GET | `/governance/break-glass/{id}` | implemented | |
| POST | `/governance/break-glass/{id}/revoke` | implemented | End grant early |
| GET | `/governance/trust-summary` | implemented | 24h trust counts (not platform SLO) |
| GET/POST | `/maintenance/vendors` | implemented | Entitlement `maintenance_depth` (Pro+) |
| PATCH/DELETE | `/maintenance/vendors/{id}` | implemented | |
| GET/POST | `/maintenance/templates` | implemented | Recurring service templates (`intervalDays` / `intervalKm` / `intervalHours`) |
| PATCH/DELETE | `/maintenance/templates/{id}` | implemented | |
| POST | `/maintenance/templates/{id}/materialize` | implemented | Creates work order; sets `engineHoursDue` when template has `intervalHours` |
| GET/POST | `/maintenance/hour-schedules` | implemented | Vehicle↔template hour thresholds (O13 CX3); entitlement `maintenance_depth` |
| PATCH/DELETE | `/maintenance/hour-schedules/{id}` | implemented | |
| GET | `/maintenance/pm-due` | implemented | Overdue/due-soon WOs + hour-schedule PM gaps; entitlement `maintenance_depth` (COMP-01 Slice A) |
| GET | `/maintenance/fault-triage` | implemented | Active DTC/fault triage + risk/recommended WO; entitlement `maintenance_depth` (COMP-08) |
| POST | `/maintenance/fault-triage/work-orders` | implemented | Create or return open WO from fault code; write + `maintenance_depth` (COMP-08) |
| GET/POST | `/maintenance/work-orders/{id}/lines` | implemented | Parts/labour lines |
| DELETE | `/maintenance/work-orders/{id}/lines/{lineId}` | implemented | |
| POST | `/maintenance/work-orders/{id}/submit-approval\|approve\|reject` | implemented | Approval states |
| GET/POST | `/maintenance/work-orders/{id}/attachments` | implemented | Invoice metadata |
| GET/POST | `/maintenance/doc-types` | implemented | Custom compliance doc types |
| PATCH/DELETE | `/maintenance/doc-types/{id}` | implemented | |
| POST | `/compliance/documents/{id}/verify` | implemented | Verification status |
| GET/PATCH | `/maintenance/reminder-settings` | implemented | Days-before + recipients; API hourly ticker |
| PATCH | `/auth/me/locale` | implemented | `en`\|`fr` |
| GET | `/ops/can-assign` | implemented | Gate preview; optional `jobId` → `roadEtaSec` when OSRM up; blocker payload includes blocking WO / DVIR ids for UI surfacing (COMP-01 Slice C) |
| GET | `/dvir/templates` | implemented | |
| POST | `/dvir` | implemented | Optional `Idempotency-Key` (`http:dvir`); web always sends (IPC W9) |
| GET | `/vehicles/{id}/dvir` | implemented | |
| POST | `/vehicles/{id}/schedule-service` | implemented | Creates work order |
| POST | `/vehicles/{id}/hitch\|unhitch` | implemented | Trailer hitch |
| GET/POST | `/fuel-logs` | implemented | Create may include `varianceL` / `varianceTip` |
| GET | `/fuel-logs/{id}/receipt` | implemented | Streams the stored fuel receipt |
| GET/POST | `/driver-shifts` | implemented | Soft roster |
| POST | `/driver-messages/{id}/read` | implemented | Sets `read_at` for Inbox |
| GET/POST | `/drivers/{id}/messages` | implemented | Driver inbox list/create |

## Internal (not in public OpenAPI product surface)

Served by **`cmd/ingest-http`** only (not `cmd/api`).

| Method | Path | Status |
|--------|------|--------|
| POST | `/internal/traccar/webhook` | implemented — ingest-http only; requires `X-Ostoul-Webhook-Secret` (401 if missing/wrong) |

## Planned in OpenAPI (not registered)

| Method | Path | Target iteration |
|--------|------|------------------|
| — | — | (none for I13; SCIM Users implemented) |

## Remaining stubs (tagged in OpenAPI)

| Area | Notes |
|------|-------|
| — | (none for I15 fan-out; Timescale/FCM/generated clients/break-glass still Deferred) |

Phase 4 shipped: `GET /orgs`, `GET /stream/alerts`, `GET /ws/fleet`, `GET|POST /drivers/{id}/messages`, OTA Traccar command + ack lifecycle (I12), SSO IdP metadata test + domain user sync.

Daily ops (O1–O6): jobs, stops/ETA worker, POD, exceptions, DVIR, schedule-service, fuel/hitch/shifts.

I8 commercial (skeleton): billing subscription + entitlements, SSO login, GDPR worker to terminal state — see [commercial](../features/commercial.md).

I11 notify-out: SMTP email + Twilio SMS behind env; fan-out emails subscribed users; driver `channel=sms` → `sent|failed`; prefs on `/auth/me` — see [notify-out](../features/notify-out.md).

IPC W8: alert rule types include `geofence_enter`/`exit`, `battery_low`, `ext_power_lost`, `fuel_sudden_drop` (eval wired in W7); Web Push VAPID channel (`webpush`) no-op when unset — see [alert-rules-webpush](../features/alert-rules-webpush.md).
IPC W7: fuel probe L3 — VCS `fuel_level_pct`, worker `fuel_sudden_drop` / `fuel.probe.drop`, `GET /fuel/probe/series` — see [fuel-probes](../features/fuel-probes.md).
O13 CC0: shared sensor registry (`telemetry.TempC` / humidity / door / engine hours) → VCS columns; `GET /cold-chain/live|series` — see [cold-chain](../features/cold-chain.md) · [o13 plan](../o13-verticals-implementation-plan.md).
O13 CC1: channels + thresholds + excursions; `coldchain-eval` worker; alerts `temp_excursion` / `humidity_excursion` / `sensor_disconnected` / `door_open_while_cooling`.
O13 CC2: series `doorIntervals` + excursion overlays + threshold bands; door alert requires temp sample; web series chart + excursion timeline.
O13 CC3: `coldchain_shipment_profiles`; shipment-profile CRUD; job link + `GET /jobs/{id}/cold-chain` strip; job detail attach UI.
O13 CC4: calibrations register + certificate; `GET /cold-chain/reports/compliance` JSON/CSV; `coldchain.calibration_due` + hourly ticker; web Calibrations + Compliance screens.

I12 OTA real: Traccar `custom` firmware channel + ack (commandResult / firmware hint / timeout) — see [ota-real](../features/ota-real.md) · ADR-0010.

I13 identity-ent: JIT SSO, SCIM Users + token rotate, runtime flags (`ota.enabled`, `experimental.ws_fleet`), JWT denylist / revoke-all — see [identity-ent](../features/identity-ent.md).

I14 commercial-full: Stripe Checkout/Portal + webhook (or admin `PATCH /billing/plan`); GDPR export artifact download; SSO login hard-gated on `sso` — see [commercial-full](../features/commercial-full.md) · ADR-0011.

I15 scale-realtime: Postgres LISTEN/NOTIFY → SSE/WS; optional Traccar position backfill — see [scale-realtime](../features/scale-realtime.md) · ADR-0012.

## Auth notes

- Local JWT login is real (`POST /auth/login`). Self-serve signup (`POST /auth/signup`) creates a starter tenant + Admin and returns a JWT (`OSTOUL_SIGNUP_ENABLED`, default true). OIDC JWKS verifier parses RSA keys when `OSTOUL_OIDC_ISSUER` is set. Keycloak: compose profile `oidc` (ADR-0009).
- Logout denylists JWT `jti` and revokes refresh tokens for the subject; `POST /auth/revoke-all` invalidates JWTs + refresh. Optional Phase B: `OSTOUL_SESSION_COOKIES=1` sets HttpOnly `ostoul_refresh` (see [session-refresh-web](../features/session-refresh-web.md)).
- SSO login: `GET /auth/sso/discover`, `POST /auth/sso/start`, `POST /auth/sso/callback` issue Ostoul JWTs + refresh after IdP code exchange. Discover/start/callback require Enterprise `sso` entitlement. Missing local users are JIT-provisioned on Enterprise.
- SCIM: Bearer `scim_…` from `POST /sso/connections/{id}/scim-token` against `/scim/v2/Users`.
- Billing: `GET /billing/subscription`; Stripe checkout/portal when configured; admin `PATCH /billing/plan` otherwise (optional `status=trialing` + `trialEndsAt`). Plan entitlements are enforced on matching routes (IPC W12 — see [entitlement-matrix.md](entitlement-matrix.md)): sold add-ons plus core `fleet` / `alerts` / `trips` / `dispatch`. Starter tenants get **403** (`meta.reason=plan_required`) on Pro+/Enterprise-only surfaces (SSO/OTA/exports/API-key/GDPR/analytics overview/…). Inactive subscription statuses (`past_due`, `canceled`, `suspended`, `expired`) return **403** (`meta.reason=subscription_inactive`) on core product APIs; billing routes remain reachable. While `trialing`, entitlements follow the locked plan (D10); elapsed trials flip to `expired` on read. In `OSTOUL_ENV=production`, a missing billing service returns **503**.
- Machine clients: create an API key, then call protected routes with `X-Api-Key: ost_…` (or `Authorization: Bearer ost_…`). Secret is returned once; hash is stored.
- RBAC: `Viewer` / `apikey:read` → read; `Dispatcher`/`Manager`/`apikey:write` → fleet mutations; `Admin`/`apikey:admin` → administration + DLQ. Mutations by unauthorized roles return **403**.
- Seed logins (password `password`): `dispatcher@atlas-transport.ma`, `driver@atlas-transport.ma` (Driver → My Jobs), `viewer@atlas-transport.ma`, `admin@atlas-transport.ma`.
- `make seed` also loads daily-ops fixtures: jobs/stops, Inbox messages, shifts, fuel variance tip, hitch on `seed_veh_1`, DVIR pass/OOS, blocking WO, late-stop exception, COMP-07 driver safety scores + coaching SLA queue + scored alerts, plus guide/screenshot coverage for vertical menus (waste runs/misses, cold excursions, rental overdue/stolen, immobilize, field-service board/SLA/POD, construction hours/movement, school safety, governance break-glass, retention, DLQ).

Conventions: [overview.md](overview.md).

## Platform routes (`/api/v1/platform`)

Gated by `OSTOUL_PLATFORM_ENABLED=true`. Platform JWT `aud=ostoul_platform` (no `tenant_id`). Mandatory MFA (15m access / 8h refresh). See [platform-control.md](../features/platform-control.md) · ADR-0016.

| Method | Path | Status | Notes |
|--------|------|--------|-------|
| POST | `/platform/auth/login` | implemented | Rate-limited; returns `{ mfaRequired \| mfaEnrollmentRequired, mfaToken }` or session |
| POST | `/platform/auth/mfa/setup` | implemented | Enroll token Bearer → `{ secret, otpauthUri }` |
| POST | `/platform/auth/mfa/verify` | implemented | Challenge or enroll token + TOTP → access + refresh |
| POST | `/platform/auth/mfa/step-up` | implemented | MFA-verified access + TOTP → `{ stepUpToken }` for `X-Ostoul-Mfa-Step-Up` |
| POST | `/platform/auth/refresh` | implemented | Rotate refresh → new access + refresh |
| POST | `/platform/auth/logout` | implemented | Denylist JWT `jti` + revoke operator refresh tokens |
| POST | `/platform/auth/revoke-all` | implemented | Revoke all refresh for caller (any authenticated operator) |
| POST | `/platform/auth/change-password` | implemented | Self-service `{ currentPassword, newPassword }` with MFA-verified JWT; forced reset uses `{ passwordChangeToken, currentPassword, newPassword }` from login |
| POST | `/platform/auth/mfa/reset` | implemented | Re-enroll: verify TOTP → `{ mfaToken }` for setup/verify flow |
| GET | `/platform/auth/me` | implemented | Requires MFA-verified platform JWT; includes `session.clientIp` + `session.ipAllowlist` readout when `OSTOUL_PLATFORM_IP_ALLOWLIST` is set |
| GET | `/platform/tenants` | implemented | Directory: `q`, `status`, `plan`, `billingAlert` (`past_due`\|`suspended`\|`trial_ending`), `sort` (`createdAt`\|`name`\|`lastActivity`), page/pageSize; counts + lastActivityAt + quotaUtilization |
| POST | `/platform/tenants` | implemented | Provision via `bootstrap.CreateTenantAdmin` (locale/tz/country/currency/trial + invite-only); reason + MFA step-up; audit `platform.tenant.create` |
| GET | `/platform/tenants/{tenantId}` | implemented | Detail read-model (includes `internalNotes`) |
| PATCH | `/platform/tenants/{tenantId}` | implemented | Metadata patch (name, locale, timezone, country, currency, internalNotes); audit `platform.tenant.update` (medium risk — no MFA step-up) |
| GET | `/platform/tenants/{tenantId}/subscription` | implemented | Wraps `billing.GetSubscription` (read-only entitlements; includes `providerCustomerId`, `providerSubscriptionId`, `stripeTestMode` when Stripe configured) |
| PATCH | `/platform/tenants/{tenantId}/subscription` | implemented | Wraps `billing.SetPlan` (plan only, keeps status); reason + MFA step-up; audit `platform.tenant.subscription.update` |
| POST | `/platform/tenants/{tenantId}/suspend` | implemented | `subscriptions.status=suspended`; reason + MFA step-up; audit before/after `platform.tenant.suspend` |
| POST | `/platform/tenants/{tenantId}/reactivate` | implemented | `subscriptions.status=active`; reason + MFA step-up; audit `platform.tenant.reactivate` |
| POST | `/platform/tenants/{tenantId}/admins/{userId}/resend-invite` | implemented | `IdentityService.IssueInvite`; reason optional; audit `platform.tenant.invite.resend` (medium — no step-up) |
| GET | `/platform/tenants/{tenantId}/usage` | implemented | Limits + usage + quotaUtilization |
| GET | `/platform/tenants/{tenantId}/health` | implemented | Transparent signals: subscription, connectivity, telemetry, dlq, quota |
| GET | `/platform/tenants/{tenantId}/users` | implemented | Catalog `org_users` for path tenant |
| GET | `/platform/tenants/{tenantId}/reliability/summary` | implemented | Wraps `reliability.Summary` (no tenant entitlement gate) |
| GET | `/platform/tenants/{tenantId}/audit` | implemented | Tenant `audit_entries` with filters: `action`, `actor`, `entity`, `from`, `to`, page/pageSize |
| GET | `/platform/health/summary` | implemented | Fleet-wide tenant/device tallies + ingestion + soft `/ready` services; degraded/critical from signal evaluation |
| GET | `/platform/health/tenants/degraded` | implemented | Tenants with health `degraded` \| `critical` (same signals as per-tenant health) |
| GET | `/platform/health/ingestion` | implemented | Outbox pending + DLQ pending + oldest outbox age; `platform.ops` |
| GET | `/platform/health/ingestion/history` | implemented | Hourly buckets (1–168h, default 24) derived from `event_outbox` + `event_dlq`; `platform.ops` |
| GET | `/platform/dlq` | implemented | Cross-tenant DLQ list (`DLQStore.List("", …)`); `platform.ops` |
| POST | `/platform/dlq/{id}/replay` | implemented | Cross-tenant replay; reason + MFA step-up; audit `platform.dlq.replay` |
| POST | `/platform/dlq/{id}/discard` | implemented | Cross-tenant discard; reason + MFA step-up; audit `platform.dlq.discard` |
| GET | `/platform/audit` | implemented | Platform `platform_audit_entries`; filters `action`, `operatorId`, `targetTenantId`, `from`, `to`, page/pageSize; list includes `targetTenantName`; `platform.audit` |
| GET | `/platform/audit/{id}` | implemented | Single platform audit entry; `platform.audit` |
| GET | `/platform/operators` | implemented | Operator directory (`q`, `status`, page); `platform.operators` (Owner) |
| POST | `/platform/operators` | implemented | Create operator; reason + MFA step-up; audit `platform.operator.create` |
| PATCH | `/platform/operators/{id}` | implemented | Patch name/roles; cannot demote last Owner; audit `platform.operator.update` |
| POST | `/platform/operators/{id}/disable` | implemented | Disable + revoke refresh; reason + MFA step-up; cannot self/last Owner; audit `platform.operator.disable` |
| GET | `/platform/support/sessions` | implemented | List support sessions (`status`, `tenantId`, `operatorId`, page); `platform.support`; non-owners see own only |
| POST | `/platform/support/sessions` | implemented | Start session; reason + MFA step-up; one active per operator; audit `platform.support.session.start` |
| GET | `/platform/support/sessions/active` | implemented | Caller’s active session or `{session:null}` |
| GET | `/platform/support/sessions/{id}` | implemented | Session detail |
| POST | `/platform/support/sessions/{id}/end` | implemented | End session; reason + MFA step-up; audit `platform.support.session.end` |
| GET | `/platform/support/sessions/{id}/vehicles` | implemented | Scoped read proxy (active own session) |
| GET | `/platform/support/sessions/{id}/devices` | implemented | Scoped read proxy; includes `plate` when device has `vehicleId` |
| GET | `/platform/support/sessions/{id}/positions` | implemented | Latest positions proxy; includes `plate` when `vehicleId` set |
| GET | `/platform/support/sessions/{id}/alerts` | implemented | Alerts proxy (`?status=`) |

Tenant JWT / API keys / SCIM tokens are rejected on `/platform/*`; platform JWT is rejected on tenant fleet routes (CI: `platform_auth_boundary_test.go`, `platform_phase6_test.go`, `platform_phase7_test.go`). Optional `OSTOUL_PLATFORM_IP_ALLOWLIST` + `OSTOUL_PLATFORM_CORS_ORIGINS` (Origin + `X-Ostoul-App` when CORS set) + login rate limit (5/min). Suspended tenants are blocked on fleet APIs via existing `subscription_inactive` gate. Support access = time-limited sessions + scoped GET proxies only — **no** silent tenant JWT minting, immobilize, exports, or GDPR under `/platform/support/*`.
