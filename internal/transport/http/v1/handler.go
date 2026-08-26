package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/analytics"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/branches"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/internal/compliancefiling"
	"github.com/ostoul/ostoul-api/internal/complianceworkspace"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/dispatchops"
	"github.com/ostoul/ostoul-api/internal/drivercompliance"
	"github.com/ostoul/ostoul-api/internal/driversafety"
	"github.com/ostoul/ostoul-api/internal/exports"
	"github.com/ostoul/ostoul-api/internal/fieldservice"
	"github.com/ostoul/ostoul-api/internal/flags"
	"github.com/ostoul/ostoul-api/internal/fleets"
	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
	"github.com/ostoul/ostoul-api/internal/gdpr"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/internal/governance"
	"github.com/ostoul/ostoul-api/internal/hardwarelifecycle"
	"github.com/ostoul/ostoul-api/internal/immobilize"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/installations"
	"github.com/ostoul/ostoul-api/internal/inventory"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/internal/notifications"
	"github.com/ostoul/ostoul-api/internal/onboarding"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/internal/portal"
	"github.com/ostoul/ostoul-api/internal/realtime"
	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/internal/reports"
	"github.com/ostoul/ostoul-api/internal/retention"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/savedviews"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/scim"
	"github.com/ostoul/ostoul-api/internal/support"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/tenants"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/internal/trips"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/internal/warranty"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/internal/webhooks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type PositionLister interface {
	ListLatest(ctx context.Context, tenantID string, limit int) ([]telemetry.Position, error)
	LatestForVehicle(ctx context.Context, tenantID, vehicleID string) (telemetry.Position, error)
}

type VehicleStateLister interface {
	ListByTenant(ctx context.Context, tenantID string) ([]vehicles.CurrentState, error)
}

type TripPlayback interface {
	Route(ctx context.Context, tenantID string, t trips.Trip) (trips.Route, error)
	Series(ctx context.Context, tenantID string, t trips.Trip) (trips.Series, error)
	Events(ctx context.Context, tenantID string, t trips.Trip) ([]trips.Event, error)
	Enrich(ctx context.Context, tenantID string, t *trips.Trip)
	EnrichLight(ctx context.Context, tenantID string, t *trips.Trip)
}

type Dependencies struct {
	Auth       auth.Authenticator
	AuthSvc    *auth.AppService
	Membership auth.UserLookup
	// Orgs updates tenant display profile (optional; nil when store is memory-only).
	Orgs          auth.OrgProfile
	Fleets        fleets.Service
	Vehicles      vehicles.Service
	Devices       devices.Service
	Alerts        alerts.Service
	Trips         trips.Service
	Geofences     geofences.Service
	Analytics     analytics.Service
	Reliability   reliability.Service
	TrackingLinks trackinglinks.Service
	Portal        portal.Service
	Onboarding    onboarding.Service
	Reports       reports.Service
	FuelAnalytics fuelanalytics.Service
	Installations installations.Service
	Inventory     inventory.Service
	HardwareLifecycle hardwarelifecycle.Service
	Warranty      warranty.Service
	Support       support.Service
	Rental        rental.Service
	School        school.Service
	Immobilize    immobilize.Service
	ColdChain     coldchain.Service
	Construction  construction.Service
	FieldService  fieldservice.Service
	Waste         waste.Service
	// Pipeline accepts normalized telemetry (Traccar + school phone GPS). Optional in tests.
	Pipeline           *ingestion.Pipeline
	Branches           branches.Service
	Roles              roles.Service
	Maintenance        maintenance.Service
	DriverCompliance     drivercompliance.Service
	ComplianceFilings    compliancefiling.Service
	ComplianceWorkspace  complianceworkspace.Service
	DriverSafety       driversafety.Service
	DispatchOps        dispatchops.Service
	SavedViews         savedviews.Service
	Retention          retention.Service
	Governance         governance.Service
	LocaleStore        LocaleStore
	PublicTrackLimiter ratelimit.KeyLimiter
	AuthLoginLimiter   ratelimit.KeyLimiter
	// SchoolPosLimiter rate-limits driver phone GPS ingest (per tenant:driver:run).
	SchoolPosLimiter ratelimit.KeyLimiter
	Env              string
	WSAllowedOrigins []string
	// SignupEnabled gates public self-serve signup (Tier C). False when Signup is nil.
	SignupEnabled bool
	// AllowBillingPlanPatch enables break-glass Admin PATCH /billing/plan when Stripe is configured.
	AllowBillingPlanPatch bool
	// AllowQueryAccessToken permits org fleet SSE/WS ?access_token= outside production (IPC W3).
	AllowQueryAccessToken bool
	// SessionCookies enables Phase B HttpOnly refresh cookie (OSTOUL_SESSION_COOKIES=1).
	SessionCookies bool
	// Metrics records auth_query_token_* counters (optional; nil in most unit tests).
	Metrics *observ.Registry
	// Signup provisions tenant + Admin; typically bootstrap.HTTPSignup.
	Signup func(ctx context.Context, req bootstrap.SignupRequest) (bootstrap.SignupResult, error)
	// Identity handles verify / reset / change-password / invite accept.
	Identity *auth.IdentityService
	// ReadyCheck probes dependencies for GET /ready (nil = always ready).
	ReadyCheck func(ctx context.Context) error
	// Routing is optional OSRM client (nil = disabled). Soft-pinged on /ready; job/trip/school route.
	Routing routing.Client
	// JobRouteCacheTTL is in-process geometry cache TTL (default 120s when unset on Handler).
	JobRouteCacheTTL time.Duration
	Positions        PositionLister
	VehicleStates    VehicleStateLister
	TripPlay         TripPlayback
	// Audit is an optional narrow inserter for tests; Catalog is used when Audit is nil.
	Audit            AuditInserter
	Catalog          catalog.Service
	Dispatch         dispatch.Service
	Webhooks         webhooks.Store
	Exports          exports.Store
	Notifications    notifications.Service
	Billing          billing.Service
	Gdpr             GdprStore
	SsoLogin         SsoLoginAPI
	Scim             *scim.Service
	Flags            *flags.Service
	Realtime         *realtime.Hub
	DLQ              DLQOperator
	Storage          storage.Store
	Idempotency      IdempotencyClaimer
	MaxImageBytes    int64
	MaxDocumentBytes int64
	// Platform control plane (ADR-0016). Nil/disabled when OSTOUL_PLATFORM_ENABLED=false.
	PlatformEnabled         bool
	PlatformAuth            *platformauth.AppService
	PlatformAuthenticator   *platformauth.JWTManager
	PlatformLoginLimiter    ratelimit.KeyLimiter
	PlatformIPAllowlist     []string
	PlatformAuditor         platformcontrol.Auditor
	PlatformAuditLog        platformcontrol.AuditLog
	PlatformOperators        platformcontrol.OperatorDirectory
	PlatformTenants          platformcontrol.TenantDirectory
	PlatformHealth           platformcontrol.PlatformHealth
	PlatformSupportSessions  platformcontrol.SupportSessions
	// PlatformCORSOrigins, when non-empty, restricts Origin on /platform/* (in addition to global CORS).
	PlatformCORSOrigins []string
	// PlatformBootstrap creates tenant+admin via bootstrap.CreateTenantAdmin (Phase 3).
	PlatformBootstrap func(ctx context.Context, opts bootstrap.Options) (bootstrap.Result, error)
	// PlatformIssueInvite overrides Identity.IssueInvite (tests / optional wiring).
	PlatformIssueInvite func(ctx context.Context, userID, email, orgName, inviterName string) error
}

// LocaleStore persists user UI locale preference.
type LocaleStore interface {
	SetUserLocale(ctx context.Context, userID, locale string) error
	GetUserLocale(ctx context.Context, userID string) (string, error)
}

// GdprStore loads GDPR request rows for download.
type GdprStore interface {
	Get(ctx context.Context, tenantID, id string) (gdpr.Request, error)
}

// IdempotencyClaimer claims HTTP Idempotency-Key values (false = already seen).
type IdempotencyClaimer interface {
	Claim(ctx context.Context, consumer, key string) (bool, error)
}

// DLQOperator is the admin / platform path for event_dlq list/replay/discard.
type DLQOperator interface {
	List(ctx context.Context, tenantID, status string, limit int) ([]outbox.DLQEntry, error)
	Get(ctx context.Context, id string) (outbox.DLQEntry, error)
	Replay(ctx context.Context, tenantID, id string) error
	Discard(ctx context.Context, tenantID, id string) error
}

type Handler struct {
	deps             Dependencies
	mux              *http.ServeMux
	jobRouteCache    *ttlcache.Cache[jobRouteGeometryCache]
	schoolRouteCache *ttlcache.Cache[schoolRouteResponse]
}

func NewHandler(deps Dependencies) *Handler {
	h := &Handler{deps: deps, mux: http.NewServeMux()}
	h.routes()
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.enforceCookieCSRF(w, r) {
		return
	}
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) routes() {
	h.mux.HandleFunc("GET /health", h.health)
	h.mux.HandleFunc("GET /api/v1/health", h.health)
	h.mux.HandleFunc("GET /ready", h.ready)
	h.mux.HandleFunc("GET /api/v1/ready", h.ready)

	h.mux.HandleFunc("POST /api/v1/auth/login", h.login)
	h.mux.HandleFunc("POST /api/v1/auth/refresh", h.refreshSession)
	h.mux.HandleFunc("POST /api/v1/auth/signup", h.signup)
	h.mux.HandleFunc("POST /api/v1/auth/verify-email", h.verifyEmail)
	h.mux.HandleFunc("POST /api/v1/auth/resend-verification", h.resendVerification)
	h.mux.HandleFunc("POST /api/v1/auth/forgot-password", h.forgotPassword)
	h.mux.HandleFunc("POST /api/v1/auth/reset-password", h.resetPassword)
	h.mux.Handle("POST /api/v1/auth/change-password", h.withAuth(h.changePassword))
	h.mux.HandleFunc("POST /api/v1/auth/accept-invite", h.acceptInvite)
	h.mux.HandleFunc("POST /api/v1/auth/mfa/totp/setup", h.mfaTotpSetup)
	h.mux.HandleFunc("POST /api/v1/auth/mfa/totp/confirm", h.mfaTotpConfirm)
	h.mux.Handle("POST /api/v1/auth/mfa/totp/disable", h.withAuth(h.mfaTotpDisable))
	h.mux.HandleFunc("POST /api/v1/auth/mfa/totp/verify", h.mfaTotpVerify)
	h.mux.HandleFunc("GET /api/v1/auth/sso/discover", h.ssoDiscover)
	h.mux.HandleFunc("POST /api/v1/auth/sso/start", h.ssoStart)
	h.mux.HandleFunc("POST /api/v1/auth/sso/callback", h.ssoCallback)
	h.mux.Handle("GET /api/v1/auth/me", h.withAuth(h.me))
	h.mux.Handle("PATCH /api/v1/auth/me/notification-prefs", h.withAuth(h.patchNotificationPrefs))
	h.mux.Handle("POST /api/v1/auth/me/web-push", h.withAuth(h.registerWebPush))
	h.mux.Handle("DELETE /api/v1/auth/me/web-push", h.withAuth(h.unregisterWebPush))
	h.mux.Handle("POST /api/v1/auth/me/push-tokens", h.withAuth(h.registerOrgPushToken))
	h.mux.Handle("DELETE /api/v1/auth/me/push-tokens/{id}", h.withAuth(h.unregisterOrgPushToken))
	h.mux.Handle("POST /api/v1/auth/logout", h.withAuth(h.logout))
	h.mux.Handle("POST /api/v1/auth/revoke-all", h.withAuth(h.revokeAllTokens))
	h.mux.Handle("GET /api/v1/orgs", h.withAuth(h.listOrgs))
	h.mux.Handle("PATCH /api/v1/orgs", h.withAdmin(h.patchOrg))
	h.mux.Handle("PUT /api/v1/orgs/logo", h.withAdmin(h.putOrgLogo))
	h.mux.Handle("DELETE /api/v1/orgs/logo", h.withAdmin(h.deleteOrgLogo))
	h.mux.Handle("GET /api/v1/orgs/logo", h.withAuth(h.getOrgLogo))
	h.mux.Handle("POST /api/v1/orgs/offboard", h.withAdmin(h.offboardOrg))
	h.mux.Handle("GET /api/v1/saved-views", h.withAuth(h.listSavedViews))
	h.mux.Handle("POST /api/v1/saved-views", h.withAuth(h.createSavedView))
	h.mux.Handle("PATCH /api/v1/saved-views/{id}", h.withAuth(h.patchSavedView))
	h.mux.Handle("DELETE /api/v1/saved-views/{id}", h.withAuth(h.deleteSavedView))
	h.mux.Handle("GET /api/v1/billing/subscription", h.withAuth(h.getBillingSubscription))
	h.mux.Handle("POST /api/v1/billing/checkout-session", h.withAdmin(h.createBillingCheckout))
	h.mux.Handle("POST /api/v1/billing/portal-session", h.withAdmin(h.createBillingPortal))
	h.mux.Handle("PATCH /api/v1/billing/plan", h.withAdmin(h.patchBillingPlan))
	h.mux.HandleFunc("POST /api/v1/billing/stripe/webhook", h.stripeWebhook)

	h.mux.Handle("GET /api/v1/overview/stats", h.withAuth(h.overviewStats))
	h.mux.Handle("GET /api/v1/analytics/hub/catalog", h.withAuth(h.analyticsHubCatalog))
	h.mux.Handle("GET /api/v1/analytics/hub/summary", h.withAuth(h.analyticsHubSummary))
	h.mux.Handle("GET /api/v1/overview/status-distribution", h.withAuth(h.overviewStatusDistribution))
	h.mux.Handle("GET /api/v1/overview/distance-trend", h.withAuth(h.overviewDistanceTrend))
	h.mux.Handle("GET /api/v1/overview/active-trips", h.withAuth(h.overviewActiveTrips))
	h.mux.Handle("GET /api/v1/overview/recent-alerts", h.withAuth(h.overviewRecentAlerts))
	h.mux.Handle("GET /api/v1/vehicles/positions", h.withAuthEnt(billing.EntitlementFleet, h.listPositions))
	h.mux.Handle("GET /api/v1/stream/positions", h.withAuthEnt(billing.EntitlementFleet, h.streamPositions))
	h.mux.Handle("GET /api/v1/stream/alerts", h.withAuthEnt(billing.EntitlementAlerts, h.streamAlerts))
	h.mux.Handle("GET /api/v1/ws/fleet", h.withAuthEnt(billing.EntitlementFleet, h.fleetWebSocket))
	h.mux.Handle("GET /api/v1/map/cities", h.withAuthEnt(billing.EntitlementFleet, h.listMapCities))

	h.mux.Handle("GET /api/v1/fleets", h.withAuthEnt(billing.EntitlementFleet, h.listFleets))
	h.mux.Handle("POST /api/v1/fleets", h.withWriteEnt(billing.EntitlementFleet, h.createFleet))
	h.mux.Handle("GET /api/v1/fleets/{id}", h.withAuthEnt(billing.EntitlementFleet, h.getFleet))
	h.mux.Handle("DELETE /api/v1/fleets/{id}", h.withWriteEnt(billing.EntitlementFleet, h.deleteFleet))
	h.mux.Handle("POST /api/v1/fleets/{id}/restore", h.withAdminEnt(billing.EntitlementFleet, h.restoreFleet))

	h.mux.Handle("GET /api/v1/vehicles", h.withAuthEnt(billing.EntitlementFleet, h.listVehicles))
	h.mux.Handle("POST /api/v1/vehicles", h.withWriteEnt(billing.EntitlementFleet, h.createVehicle))
	h.mux.Handle("GET /api/v1/vehicles/{id}", h.withAuthEnt(billing.EntitlementFleet, h.getVehicle))
	h.mux.Handle("GET /api/v1/vehicles/{id}/service-history", h.withAuthEnt(billing.EntitlementFleet, h.getVehicleServiceHistory))
	h.mux.Handle("GET /api/v1/vehicles/{id}/return-to-depot", h.withAuthEnt(billing.EntitlementFleet, h.getVehicleReturnToDepot))
	h.mux.Handle("PATCH /api/v1/vehicles/{id}", h.withWriteEnt(billing.EntitlementFleet, h.updateVehicle))
	h.mux.Handle("DELETE /api/v1/vehicles/{id}", h.withWriteEnt(billing.EntitlementFleet, h.deleteVehicle))
	h.mux.Handle("POST /api/v1/vehicles/{id}/restore", h.withAdminEnt(billing.EntitlementFleet, h.restoreVehicle))
	h.mux.Handle("POST /api/v1/vehicles/{id}/assign-driver", h.withWriteEnt(billing.EntitlementFleet, h.assignVehicleDriver))
	h.mux.Handle("POST /api/v1/vehicles/{id}/schedule-service", h.withWriteEnt(billing.EntitlementFleet, h.scheduleVehicleService))
	h.mux.Handle("POST /api/v1/vehicles/{id}/hitch", h.withWriteEnt(billing.EntitlementFleet, h.hitchVehicle))
	h.mux.Handle("POST /api/v1/vehicles/{id}/unhitch", h.withWriteEnt(billing.EntitlementFleet, h.unhitchVehicle))
	h.mux.Handle("GET /api/v1/vehicles/{id}/dvir", h.withAuthEnt(billing.EntitlementFleet, h.listVehicleDVIR))
	h.mux.Handle("PUT /api/v1/vehicles/{id}/photo", h.withWriteEnt(billing.EntitlementFleet, h.putVehiclePhoto))
	h.mux.Handle("DELETE /api/v1/vehicles/{id}/photo", h.withWriteEnt(billing.EntitlementFleet, h.deleteVehiclePhoto))

	h.mux.Handle("GET /api/v1/files/{entityType}/{entityId}/photo", h.withAuth(h.getEntityPhoto))

	h.mux.Handle("GET /api/v1/jobs", h.withAuth(h.listJobs))
	h.mux.Handle("POST /api/v1/jobs", h.withWrite(h.createJob))
	h.mux.Handle("GET /api/v1/jobs/{id}", h.withAuth(h.getJob))
	h.mux.Handle("GET /api/v1/jobs/{id}/route", h.withAuth(h.getJobRoute))
	h.mux.Handle("POST /api/v1/jobs/{id}/optimize", h.withWrite(h.optimizeJobStops))
	h.mux.Handle("POST /api/v1/jobs/{id}/optimize/apply", h.withWrite(h.optimizeJobStopsApply))
	h.mux.Handle("PATCH /api/v1/jobs/{id}", h.withWrite(h.updateJob))
	h.mux.Handle("POST /api/v1/jobs/{id}/assign", h.withWrite(h.assignJob))
	h.mux.Handle("POST /api/v1/jobs/{id}/status", h.withDriverWrite(h.setJobStatusWithOps))
	h.mux.Handle("GET /api/v1/jobs/{id}/timeline", h.withAuth(h.jobTimeline))
	h.mux.Handle("POST /api/v1/jobs/{id}/stops", h.withWrite(h.addJobStop))
	h.mux.Handle("PUT /api/v1/jobs/{id}/stops/order", h.withWrite(h.reorderJobStops))

	h.mux.Handle("GET /api/v1/dispatch/templates", h.withAuth(h.listJobTemplates))
	h.mux.Handle("POST /api/v1/dispatch/templates", h.withWrite(h.createJobTemplate))
	h.mux.Handle("PATCH /api/v1/dispatch/templates/{id}", h.withWrite(h.patchJobTemplate))
	h.mux.Handle("DELETE /api/v1/dispatch/templates/{id}", h.withWrite(h.deleteJobTemplate))
	h.mux.Handle("POST /api/v1/dispatch/templates/{id}/materialize", h.withWrite(h.materializeJobTemplate))
	h.mux.Handle("GET /api/v1/dispatch/schedules", h.withAuth(h.listJobSchedules))
	h.mux.Handle("POST /api/v1/dispatch/schedules", h.withWrite(h.createJobSchedule))
	h.mux.Handle("PATCH /api/v1/dispatch/schedules/{id}", h.withWrite(h.patchJobSchedule))
	h.mux.Handle("DELETE /api/v1/dispatch/schedules/{id}", h.withWrite(h.deleteJobSchedule))
	h.mux.Handle("GET /api/v1/dispatch/failure-reasons", h.withAuth(h.listFailureReasons))
	h.mux.Handle("POST /api/v1/dispatch/failure-reasons", h.withWrite(h.createFailureReason))
	h.mux.Handle("PATCH /api/v1/dispatch/failure-reasons/{id}", h.withWrite(h.patchFailureReason))
	h.mux.Handle("DELETE /api/v1/dispatch/failure-reasons/{id}", h.withWrite(h.deleteFailureReason))
	h.mux.Handle("POST /api/v1/dispatch/jobs/import", h.withWrite(h.importJobsCSV))
	h.mux.Handle("GET /api/v1/dispatch/settings", h.withAuth(h.getDispatchSettings))
	h.mux.Handle("PATCH /api/v1/dispatch/settings", h.withWrite(h.patchDispatchSettings))
	h.mux.Handle("PATCH /api/v1/jobs/{id}/stops/{stopId}", h.withWrite(h.updateJobStop))
	h.mux.Handle("DELETE /api/v1/jobs/{id}/stops/{stopId}", h.withWrite(h.deleteJobStop))
	h.mux.Handle("POST /api/v1/jobs/{id}/stops/{stopId}/arrive", h.withDriverWrite(h.arriveJobStop))
	h.mux.Handle("POST /api/v1/jobs/{id}/stops/{stopId}/complete", h.withDriverWrite(h.completeJobStop))
	h.mux.Handle("POST /api/v1/jobs/{id}/stops/{stopId}/skip", h.withDriverWrite(h.skipJobStop))
	h.mux.Handle("POST /api/v1/jobs/{id}/stops/{stopId}/pod", h.withDriverWrite(h.submitPOD))
	h.mux.Handle("GET /api/v1/jobs/pods/{podId}/{kind}", h.withAuth(h.getPODFile))
	h.mux.Handle("GET /api/v1/drivers/me/jobs", h.withAuth(h.listMyJobs))
	h.mux.Handle("GET /api/v1/ops/exceptions", h.withAuth(h.listExceptions))
	h.mux.Handle("GET /api/v1/reliability/summary", h.withAuth(h.reliabilitySummary))
	h.mux.Handle("GET /api/v1/reliability/vehicles", h.withAuth(h.reliabilityVehicles))
	h.mux.Handle("GET /api/v1/reliability/vehicles/{id}", h.withAuth(h.reliabilityVehicleDetail))
	h.mux.Handle("GET /api/v1/reliability/vehicles/{id}/ops-context", h.withAuth(h.reliabilityVehicleOpsContext))
	h.mux.Handle("POST /api/v1/reliability/vehicles/{id}/support-ticket", h.withWrite(h.reliabilityCreateSupportTicket))
	h.mux.Handle("GET /api/v1/reliability/vehicles/{id}/timeline", h.withAuth(h.reliabilityVehicleTimeline))
	h.mux.Handle("POST /api/v1/jobs/{id}/tracking-links", h.withWrite(h.createTrackingLink))
	h.mux.Handle("GET /api/v1/jobs/{id}/tracking-links", h.withAuth(h.listTrackingLinks))
	h.mux.Handle("POST /api/v1/tracking-links/{id}/revoke", h.withWrite(h.revokeTrackingLink))
	h.mux.Handle("GET /api/v1/tracking-links/analytics", h.withAuth(h.trackingLinksTenantAnalytics))
	h.mux.Handle("GET /api/v1/tracking-links/by-job/{id}/analytics", h.withAuth(h.trackingLinksJobAnalytics))
	h.mux.Handle("GET /api/v1/portal/settings", h.withAuth(h.getPortalSettings))
	h.mux.Handle("PATCH /api/v1/portal/settings", h.withAdmin(h.patchPortalSettings))
	h.mux.HandleFunc("GET /api/v1/public/track/{token}", h.publicTrack)
	h.mux.HandleFunc("GET /api/v1/public/track/{token}/pod/{kind}", h.publicTrackPOD)
	h.mux.HandleFunc("GET /api/v1/public/track/{token}/logo", h.publicTrackLogo)
	h.mux.HandleFunc("GET /api/v1/public/school/share/{token}", h.publicSchoolShare)
	h.mux.Handle("GET /api/v1/onboarding", h.withAuth(h.getOnboarding))
	h.mux.Handle("GET /api/v1/onboarding/summary", h.withAuth(h.getOnboardingSummary))
	h.mux.Handle("POST /api/v1/onboarding/steps/{id}/complete", h.withWrite(h.completeOnboardingStep))
	h.mux.Handle("POST /api/v1/onboarding/steps/{id}/dismiss", h.withWrite(h.dismissOnboardingStep))
	h.mux.Handle("GET /api/v1/onboarding/templates/{entity}", h.withAuth(h.getOnboardingTemplate))
	h.mux.Handle("POST /api/v1/onboarding/import/{entity}", h.withWrite(h.importOnboardingCSV))
	h.mux.Handle("GET /api/v1/report-schedules", h.withAdmin(h.listReportSchedules))
	h.mux.Handle("POST /api/v1/report-schedules", h.withAdmin(h.createReportSchedule))
	h.mux.Handle("POST /api/v1/report-schedules/preview", h.withAdmin(h.previewReportSchedule))
	h.mux.Handle("DELETE /api/v1/report-schedules/{id}", h.withAdmin(h.deleteReportSchedule))
	h.mux.Handle("POST /api/v1/report-schedules/{id}/run", h.withAdmin(h.runReportSchedule))
	h.mux.Handle("GET /api/v1/report-runs", h.withAdmin(h.listReportRuns))
	h.mux.Handle("GET /api/v1/report-runs/{id}/html", h.withAdmin(h.getReportRunHTML))
	h.mux.Handle("GET /api/v1/fuel/analytics/summary", h.withAuth(h.fuelAnalyticsSummary))
	h.mux.Handle("GET /api/v1/fuel/analytics/by-vehicle", h.withAuth(h.fuelAnalyticsByVehicle))
	h.mux.Handle("GET /api/v1/fuel/probe/series", h.withAuth(h.fuelProbeSeries))
	h.mux.Handle("GET /api/v1/cold-chain/series", h.withAuth(h.coldChainSeries))
	h.mux.Handle("GET /api/v1/cold-chain/live", h.withAuth(h.coldChainLive))
	h.mux.Handle("GET /api/v1/cold-chain/channels", h.withAuth(h.listColdChainChannels))
	h.mux.Handle("POST /api/v1/cold-chain/channels", h.withWrite(h.createColdChainChannel))
	h.mux.Handle("PATCH /api/v1/cold-chain/channels/{id}", h.withWrite(h.patchColdChainChannel))
	h.mux.Handle("GET /api/v1/cold-chain/thresholds", h.withAuth(h.getColdChainThreshold))
	h.mux.Handle("PUT /api/v1/cold-chain/thresholds", h.withWrite(h.putColdChainThreshold))
	h.mux.Handle("GET /api/v1/cold-chain/excursions", h.withAuth(h.listColdChainExcursions))
	h.mux.Handle("POST /api/v1/cold-chain/excursions/{id}/ack", h.withWrite(h.ackColdChainExcursion))
	h.mux.Handle("GET /api/v1/cold-chain/shipment-profiles", h.withAuth(h.listColdChainShipmentProfiles))
	h.mux.Handle("POST /api/v1/cold-chain/shipment-profiles", h.withWrite(h.createColdChainShipmentProfile))
	h.mux.Handle("POST /api/v1/jobs/{id}/cold-chain-profile", h.withWrite(h.linkJobColdChainProfile))
	h.mux.Handle("GET /api/v1/jobs/{id}/cold-chain", h.withAuth(h.getJobColdChain))
	h.mux.Handle("GET /api/v1/cold-chain/calibrations", h.withAuth(h.listColdChainCalibrations))
	h.mux.Handle("POST /api/v1/cold-chain/calibrations", h.withWrite(h.createColdChainCalibration))
	h.mux.Handle("PATCH /api/v1/cold-chain/calibrations/{id}", h.withWrite(h.patchColdChainCalibration))
	h.mux.Handle("GET /api/v1/cold-chain/calibrations/{id}/certificate", h.withAuth(h.downloadColdChainCalibrationCert))
	h.mux.Handle("GET /api/v1/cold-chain/reports/compliance", h.withAuth(h.coldChainComplianceReport))

	h.mux.Handle("GET /api/v1/construction/assets", h.withAuth(h.listConstructionAssets))
	h.mux.Handle("GET /api/v1/construction/assets/{vehicleId}", h.withAuth(h.getConstructionAsset))
	h.mux.Handle("PATCH /api/v1/construction/assets/{vehicleId}", h.withWrite(h.patchConstructionAsset))
	h.mux.Handle("GET /api/v1/construction/hours", h.withAuth(h.listConstructionHours))
	h.mux.Handle("GET /api/v1/construction/reports/utilization", h.withAuth(h.constructionUtilization))
	h.mux.Handle("GET /api/v1/construction/worksites", h.withAuth(h.listConstructionWorksites))
	h.mux.Handle("POST /api/v1/construction/worksites", h.withWrite(h.createConstructionWorksite))
	h.mux.Handle("GET /api/v1/construction/worksites/{id}", h.withAuth(h.getConstructionWorksite))
	h.mux.Handle("PATCH /api/v1/construction/worksites/{id}", h.withWrite(h.patchConstructionWorksite))
	h.mux.Handle("GET /api/v1/construction/assignments", h.withAuth(h.listConstructionAssignments))
	h.mux.Handle("POST /api/v1/construction/assignments", h.withWrite(h.createConstructionAssignment))
	h.mux.Handle("GET /api/v1/construction/movement-events", h.withAuth(h.listConstructionMovementEvents))
	h.mux.Handle("POST /api/v1/construction/movement-events/{id}/ack", h.withWrite(h.ackConstructionMovementEvent))

	h.mux.Handle("GET /api/v1/field-service/presets", h.withAuth(h.listFieldServicePresets))
	h.mux.Handle("POST /api/v1/field-service/presets", h.withWrite(h.createFieldServicePreset))
	h.mux.Handle("GET /api/v1/field-service/presets/{id}", h.withAuth(h.getFieldServicePreset))
	h.mux.Handle("PATCH /api/v1/field-service/presets/{id}", h.withWrite(h.patchFieldServicePreset))
	h.mux.Handle("POST /api/v1/field-service/jobs", h.withWrite(h.createFieldServiceJob))
	h.mux.Handle("GET /api/v1/field-service/board", h.withAuth(h.fieldServiceBoard))
	h.mux.Handle("POST /api/v1/field-service/jobs/{id}/tracking-link", h.withWrite(h.createFieldServiceTrackingLink))
	h.mux.Handle("GET /api/v1/field-service/jobs/{id}/proof-pack", h.withAuth(h.fieldServiceProofPack))
	h.mux.Handle("GET /api/v1/field-service/proof-pack-templates", h.withAuth(h.listProofPackTemplates))
	h.mux.Handle("POST /api/v1/field-service/proof-pack-templates", h.withWrite(h.createProofPackTemplate))
	h.mux.Handle("PATCH /api/v1/field-service/proof-pack-templates/{id}", h.withWrite(h.patchProofPackTemplate))
	h.mux.Handle("DELETE /api/v1/field-service/proof-pack-templates/{id}", h.withWrite(h.deleteProofPackTemplate))
	h.mux.Handle("GET /api/v1/field-service/reports/sla", h.withAuth(h.fieldServiceSLAReport))

	h.mux.Handle("GET /api/v1/waste/contracts", h.withAuth(h.listWasteContracts))
	h.mux.Handle("POST /api/v1/waste/contracts", h.withWrite(h.createWasteContract))
	h.mux.Handle("GET /api/v1/waste/contracts/{id}", h.withAuth(h.getWasteContract))
	h.mux.Handle("PATCH /api/v1/waste/contracts/{id}", h.withWrite(h.patchWasteContract))
	h.mux.Handle("GET /api/v1/waste/routes", h.withAuth(h.listWasteRoutes))
	h.mux.Handle("POST /api/v1/waste/routes", h.withWrite(h.createWasteRoute))
	h.mux.Handle("GET /api/v1/waste/routes/{id}", h.withAuth(h.getWasteRoute))
	h.mux.Handle("PATCH /api/v1/waste/routes/{id}", h.withWrite(h.patchWasteRoute))
	h.mux.Handle("GET /api/v1/waste/routes/{id}/stops", h.withAuth(h.listWasteRouteStops))
	h.mux.Handle("POST /api/v1/waste/routes/{id}/stops", h.withWrite(h.createWasteRouteStop))
	h.mux.Handle("POST /api/v1/waste/routes/{id}/reorder-stops", h.withWrite(h.reorderWasteRouteStops))
	h.mux.Handle("PATCH /api/v1/waste/stops/{id}", h.withWrite(h.patchWasteStop))
	h.mux.Handle("DELETE /api/v1/waste/stops/{id}", h.withWrite(h.deleteWasteStop))
	h.mux.Handle("POST /api/v1/waste/runs/generate", h.withWrite(h.generateWasteRuns))
	h.mux.Handle("GET /api/v1/waste/runs", h.withAuth(h.listWasteRuns))
	h.mux.Handle("GET /api/v1/waste/runs/{id}", h.withAuth(h.getWasteRun))
	h.mux.Handle("PATCH /api/v1/waste/runs/{id}", h.withWrite(h.patchWasteRun))
	h.mux.Handle("POST /api/v1/waste/runs/{id}/start", h.withWrite(h.startWasteRun))
	h.mux.Handle("POST /api/v1/waste/runs/{id}/complete", h.withWrite(h.completeWasteRun))
	h.mux.Handle("GET /api/v1/waste/runs/{id}/progress", h.withAuth(h.wasteRunProgress))
	h.mux.Handle("POST /api/v1/waste/runs/{id}/stops/{stopId}/service", h.withDriverWrite(h.serviceWasteRunStop))
	h.mux.Handle("GET /api/v1/waste/runs/{id}/stops/{stopId}/evidence", h.withAuth(h.getWasteStopEvidence))
	h.mux.Handle("POST /api/v1/waste/runs/{id}/stops/{stopId}/skip", h.withDriverWrite(h.skipWasteRunStop))
	h.mux.Handle("GET /api/v1/waste/misses", h.withAuth(h.listWasteMisses))
	h.mux.Handle("GET /api/v1/waste/reports/completion", h.withAuth(h.wasteCompletionReport))

	h.mux.Handle("GET /api/v1/fuel/imports/template", h.withAuth(h.getFuelImportTemplate))
	h.mux.Handle("GET /api/v1/fuel/imports", h.withAuth(h.listFuelImports))
	h.mux.Handle("POST /api/v1/fuel/imports", h.withWrite(h.createFuelImport))
	h.mux.Handle("GET /api/v1/fuel/imports/{id}", h.withAuth(h.getFuelImport))
	h.mux.Handle("GET /api/v1/fuel/reconciliation/transactions", h.withAuth(h.listFuelTransactions))
	h.mux.Handle("GET /api/v1/fuel/reconciliation/summary", h.withAuth(h.getFuelReconciliationSummary))
	h.mux.Handle("POST /api/v1/fuel/reconciliation/detect", h.withWrite(h.detectFuelFillEvents))
	h.mux.Handle("POST /api/v1/fuel/reconciliation/transactions/{id}/match", h.withWrite(h.matchFuelTransaction))
	h.mux.Handle("POST /api/v1/fuel/reconciliation/transactions/{id}/dismiss", h.withWrite(h.dismissFuelTransaction))
	h.mux.Handle("GET /api/v1/fuel/fraud/exceptions", h.withAuth(h.listFuelFraudExceptions))
	h.mux.Handle("GET /api/v1/fuel/fraud/summary", h.withAuth(h.getFuelFraudSummary))
	h.mux.Handle("POST /api/v1/fuel/fraud/exceptions/{id}/resolve", h.withWrite(h.resolveFuelFraudException))
	h.mux.Handle("GET /api/v1/fuel/fraud/policies", h.withAuth(h.getFuelSpendPolicy))
	h.mux.Handle("PUT /api/v1/fuel/fraud/policies", h.withWrite(h.putFuelSpendPolicy))
	h.mux.Handle("GET /api/v1/fuel/supplier-mappings", h.withAuth(h.listFuelSupplierMappings))
	h.mux.Handle("POST /api/v1/fuel/supplier-mappings", h.withWrite(h.createFuelSupplierMapping))
	h.mux.Handle("GET /api/v1/fuel/supplier-mappings/{id}", h.withAuth(h.getFuelSupplierMapping))
	h.mux.Handle("PATCH /api/v1/fuel/supplier-mappings/{id}", h.withWrite(h.updateFuelSupplierMapping))
	h.mux.Handle("DELETE /api/v1/fuel/supplier-mappings/{id}", h.withWrite(h.deleteFuelSupplierMapping))
	h.mux.Handle("GET /api/v1/installations", h.withAuth(h.listInstallations))
	h.mux.Handle("POST /api/v1/installations", h.withWrite(h.createInstallation))
	h.mux.Handle("GET /api/v1/installations/{id}", h.withAuth(h.getInstallation))
	h.mux.Handle("POST /api/v1/installations/{id}/start", h.withWrite(h.startInstallation))
	h.mux.Handle("PATCH /api/v1/installations/{id}/steps/{step}", h.withWrite(h.updateInstallationStep))
	h.mux.Handle("POST /api/v1/installations/{id}/refresh-signals", h.withWrite(h.refreshInstallationSignals))
	h.mux.Handle("POST /api/v1/installations/{id}/photos", h.withWrite(h.uploadInstallationPhoto))
	h.mux.Handle("POST /api/v1/installations/{id}/complete", h.withWrite(h.completeInstallation))
	h.mux.Handle("GET /api/v1/installations/{id}/report", h.withAuth(h.getInstallationReport))

	h.mux.Handle("GET /api/v1/hardware-stock/items", h.withAuth(h.listHardwareStockItems))
	h.mux.Handle("POST /api/v1/hardware-stock/items", h.withWrite(h.createHardwareStockItem))
	h.mux.Handle("GET /api/v1/hardware-stock/items/{id}", h.withAuth(h.getHardwareStockItem))
	h.mux.Handle("PATCH /api/v1/hardware-stock/items/{id}", h.withWrite(h.patchHardwareStockItem))
	h.mux.Handle("POST /api/v1/hardware-stock/items/{id}/reserve", h.withWrite(h.reserveHardwareStockItem))
	h.mux.Handle("POST /api/v1/hardware-stock/items/{id}/assign", h.withWrite(h.assignHardwareStockItem))
	h.mux.Handle("POST /api/v1/hardware-stock/items/{id}/return", h.withWrite(h.returnHardwareStockItem))
	h.mux.Handle("POST /api/v1/hardware-stock/items/{id}/retire", h.withWrite(h.retireHardwareStockItem))
	h.mux.Handle("GET /api/v1/hardware-stock/sims", h.withAuth(h.listHardwareStockSIMs))
	h.mux.Handle("POST /api/v1/hardware-stock/sims", h.withWrite(h.createHardwareStockSIM))
	h.mux.Handle("GET /api/v1/hardware-stock/sims/{id}", h.withAuth(h.getHardwareStockSIM))
	h.mux.Handle("PATCH /api/v1/hardware-stock/sims/{id}", h.withWrite(h.patchHardwareStockSIM))
	h.mux.Handle("POST /api/v1/hardware-stock/sims/{id}/reserve", h.withWrite(h.reserveHardwareStockSIM))
	h.mux.Handle("POST /api/v1/hardware-stock/sims/{id}/assign", h.withWrite(h.assignHardwareStockSIM))
	h.mux.Handle("POST /api/v1/hardware-stock/sims/{id}/return", h.withWrite(h.returnHardwareStockSIM))
	h.mux.Handle("POST /api/v1/hardware-stock/sims/{id}/retire", h.withWrite(h.retireHardwareStockSIM))
	h.mux.Handle("GET /api/v1/hardware-stock/summary", h.withAuth(h.hardwareStockSummary))

	h.mux.Handle("GET /api/v1/hardware-lifecycle/summary", h.withAuth(h.getHardwareLifecycleSummary))
	h.mux.Handle("GET /api/v1/hardware-lifecycle/devices/{id}", h.withAuth(h.getHardwareLifecycleDevice))
	h.mux.Handle("GET /api/v1/hardware-lifecycle/sim-alerts", h.withAuth(h.listHardwareLifecycleSIMAlerts))
	h.mux.Handle("GET /api/v1/hardware-lifecycle/accessories", h.withAuth(h.listHardwareLifecycleAccessories))
	h.mux.Handle("POST /api/v1/hardware-lifecycle/accessories", h.withWrite(h.createHardwareLifecycleAccessory))
	h.mux.Handle("PATCH /api/v1/hardware-lifecycle/accessories/{id}", h.withWrite(h.patchHardwareLifecycleAccessory))
	h.mux.Handle("DELETE /api/v1/hardware-lifecycle/accessories/{id}", h.withWrite(h.deleteHardwareLifecycleAccessory))

	h.mux.Handle("GET /api/v1/warranties", h.withAuth(h.listWarranties))
	h.mux.Handle("POST /api/v1/warranties", h.withWrite(h.createWarranty))
	h.mux.Handle("GET /api/v1/warranties/{id}", h.withAuth(h.getWarranty))
	h.mux.Handle("PATCH /api/v1/warranties/{id}", h.withWrite(h.patchWarranty))
	h.mux.Handle("GET /api/v1/rma", h.withAuth(h.listRMA))
	h.mux.Handle("POST /api/v1/rma", h.withWrite(h.createRMA))
	h.mux.Handle("GET /api/v1/rma/{id}", h.withAuth(h.getRMA))
	h.mux.Handle("PATCH /api/v1/rma/{id}", h.withWrite(h.patchRMA))
	h.mux.Handle("POST /api/v1/rma/{id}/approve", h.withWrite(h.approveRMA))
	h.mux.Handle("POST /api/v1/rma/{id}/reject", h.withWrite(h.rejectRMA))
	h.mux.Handle("POST /api/v1/rma/{id}/replace", h.withWrite(h.replaceRMA))
	h.mux.Handle("POST /api/v1/rma/{id}/close", h.withWrite(h.closeRMA))

	h.mux.Handle("GET /api/v1/support/tickets", h.withAuth(h.listSupportTickets))
	h.mux.Handle("POST /api/v1/support/tickets", h.withWrite(h.createSupportTicket))
	h.mux.Handle("GET /api/v1/support/tickets/{id}", h.withAuth(h.getSupportTicket))
	h.mux.Handle("PATCH /api/v1/support/tickets/{id}", h.withWrite(h.patchSupportTicket))
	h.mux.Handle("POST /api/v1/support/tickets/{id}/resolve", h.withWrite(h.resolveSupportTicket))
	h.mux.Handle("POST /api/v1/support/tickets/{id}/close", h.withWrite(h.closeSupportTicket))
	h.mux.Handle("GET /api/v1/support/tickets/{id}/notes", h.withAuth(h.listSupportTicketNotes))
	h.mux.Handle("POST /api/v1/support/tickets/{id}/notes", h.withWrite(h.addSupportTicketNote))

	h.mux.Handle("GET /api/v1/rental/customers", h.withAuth(h.listRentalCustomers))
	h.mux.Handle("POST /api/v1/rental/customers", h.withWrite(h.createRentalCustomer))
	h.mux.Handle("GET /api/v1/rental/customers/{id}", h.withAuth(h.getRentalCustomer))
	h.mux.Handle("PATCH /api/v1/rental/customers/{id}", h.withWrite(h.patchRentalCustomer))
	h.mux.Handle("GET /api/v1/rental/rate-plans", h.withAuth(h.listRentalRatePlans))
	h.mux.Handle("POST /api/v1/rental/rate-plans", h.withWrite(h.createRentalRatePlan))
	h.mux.Handle("GET /api/v1/rental/rate-plans/{id}", h.withAuth(h.getRentalRatePlan))
	h.mux.Handle("PATCH /api/v1/rental/rate-plans/{id}", h.withWrite(h.patchRentalRatePlan))
	h.mux.Handle("GET /api/v1/rental/agreements", h.withAuth(h.listRentalAgreements))
	h.mux.Handle("POST /api/v1/rental/agreements", h.withWrite(h.createRentalAgreement))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}", h.withAuth(h.getRentalAgreement))
	h.mux.Handle("PATCH /api/v1/rental/agreements/{id}", h.withWrite(h.patchRentalAgreement))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/reserve", h.withWrite(h.reserveRentalAgreement))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/activate", h.withWrite(h.activateRentalAgreement))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/cancel", h.withWrite(h.cancelRentalAgreement))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/close", h.withWrite(h.closeRentalAgreement))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/checkout", h.withWrite(h.checkoutRentalAgreement))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/checkout", h.withAuth(h.getRentalCheckout))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/return", h.withWrite(h.returnRentalAgreement))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/return", h.withAuth(h.getRentalReturn))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/return/photos", h.withWrite(h.uploadRentalReturnPhoto))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/return/photos/{idx}", h.withAuth(h.getRentalReturnPhoto))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/renter-review", h.withWrite(h.createRentalRenterReview))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/renter-review", h.withAuth(h.getRentalRenterReview))
	h.mux.Handle("GET /api/v1/rental/customers/{id}/history", h.withAuth(h.getRentalCustomerHistory))
	h.mux.Handle("GET /api/v1/rental/customers/{id}/reviews", h.withAuth(h.listRentalCustomerReviews))
	h.mux.Handle("GET /api/v1/rental/renter-reviews/flags", h.withAdmin(h.listRentalReviewFlags))
	h.mux.Handle("POST /api/v1/rental/renter-reviews/flags/{id}/resolve", h.withAdmin(h.resolveRentalReviewFlag))
	h.mux.Handle("POST /api/v1/rental/renter-reviews/{id}/flags", h.withWrite(h.flagRentalRenterReview))
	h.mux.Handle("POST /api/v1/rental/renter-reviews/{id}/visibility", h.withAdmin(h.setRentalRenterReviewVisibility))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/extend", h.withWrite(h.extendRentalAgreement))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/damage", h.withAuth(h.listRentalDamage))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/damage", h.withWrite(h.createRentalDamage))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/breaches", h.withAuth(h.listRentalBreaches))
	h.mux.Handle("PUT /api/v1/rental/agreements/{id}/limits", h.withWrite(h.setRentalAgreementLimits))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/geofences", h.withAuth(h.listRentalAgreementGeofences))
	h.mux.Handle("GET /api/v1/rental/agreements/{id}/charges", h.withAuth(h.listRentalCharges))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/charges/recompute", h.withWrite(h.recomputeRentalCharges))
	h.mux.Handle("POST /api/v1/rental/agreements/{id}/stolen", h.withWrite(h.declareRentalStolen))
	h.mux.Handle("GET /api/v1/rental/stolen", h.withAuth(h.listRentalStolen))
	h.mux.Handle("GET /api/v1/rental/stolen/{id}", h.withAuth(h.getRentalStolen))
	h.mux.Handle("POST /api/v1/rental/stolen/{id}/resolve", h.withWrite(h.resolveRentalStolen))
	h.mux.Handle("POST /api/v1/rental/stolen/{id}/immobilize", h.withWrite(h.requestStolenImmobilize))
	h.mux.Handle("GET /api/v1/rental/overdue", h.withAuth(h.listRentalOverdue))
	h.mux.Handle("GET /api/v1/rental/reports/utilization", h.withAuth(h.listRentalUtilization))
	h.mux.Handle("GET /api/v1/rental/availability", h.withAuth(h.listRentalAvailability))
	h.mux.Handle("POST /api/v1/rental/blocks", h.withWrite(h.createRentalBlock))
	h.mux.Handle("GET /api/v1/rental/blocks/{id}", h.withAuth(h.getRentalBlock))
	h.mux.Handle("PATCH /api/v1/rental/blocks/{id}", h.withWrite(h.patchRentalBlock))
	h.mux.Handle("DELETE /api/v1/rental/blocks/{id}", h.withWrite(h.deleteRentalBlock))

	h.mux.Handle("GET /api/v1/school/students", h.withAuth(h.listSchoolStudents))
	h.mux.Handle("POST /api/v1/school/students", h.withWrite(h.createSchoolStudent))
	h.mux.Handle("GET /api/v1/school/students/{id}", h.withAuth(h.getSchoolStudent))
	h.mux.Handle("PATCH /api/v1/school/students/{id}", h.withWrite(h.patchSchoolStudent))
	h.mux.Handle("GET /api/v1/school/students/{id}/guardians", h.withAuth(h.listSchoolStudentGuardians))
	h.mux.Handle("POST /api/v1/school/students/{id}/guardians", h.withWrite(h.linkSchoolGuardian))
	h.mux.Handle("DELETE /api/v1/school/students/{id}/guardians/{guardianId}", h.withWrite(h.unlinkSchoolGuardian))
	h.mux.Handle("GET /api/v1/school/students/{id}/share-links", h.withAuth(h.listSchoolShareLinks))
	h.mux.Handle("POST /api/v1/school/students/{id}/share-links", h.withWrite(h.createSchoolShareLink))
	h.mux.Handle("POST /api/v1/school/share-links/{id}/revoke", h.withWrite(h.revokeSchoolShareLink))
	h.mux.Handle("GET /api/v1/school/guardians", h.withAuth(h.listSchoolGuardians))
	h.mux.Handle("POST /api/v1/school/guardians", h.withWrite(h.createSchoolGuardian))
	h.mux.Handle("GET /api/v1/school/guardians/{id}", h.withAuth(h.getSchoolGuardian))
	h.mux.Handle("PATCH /api/v1/school/guardians/{id}", h.withWrite(h.patchSchoolGuardian))
	h.mux.Handle("POST /api/v1/school/guardians/{id}/invite", h.withWrite(h.inviteSchoolGuardian))
	h.mux.Handle("GET /api/v1/school/routes", h.withAuth(h.listSchoolRoutes))
	h.mux.Handle("POST /api/v1/school/routes", h.withWrite(h.createSchoolRoute))
	h.mux.Handle("GET /api/v1/school/routes/{id}", h.withAuth(h.getSchoolRoute))
	h.mux.Handle("GET /api/v1/school/routes/{id}/route", h.withAuth(h.getSchoolRouteGeometry))
	h.mux.Handle("PATCH /api/v1/school/routes/{id}", h.withWrite(h.patchSchoolRoute))
	h.mux.Handle("GET /api/v1/school/routes/{id}/stops", h.withAuth(h.listSchoolRouteStops))
	h.mux.Handle("POST /api/v1/school/routes/{id}/stops", h.withWrite(h.createSchoolRouteStop))
	h.mux.Handle("PUT /api/v1/school/routes/{id}/stops/reorder", h.withWrite(h.reorderSchoolRouteStops))
	h.mux.Handle("GET /api/v1/school/stops/{id}", h.withAuth(h.getSchoolStop))
	h.mux.Handle("PATCH /api/v1/school/stops/{id}", h.withWrite(h.patchSchoolStop))
	h.mux.Handle("DELETE /api/v1/school/stops/{id}", h.withWrite(h.deleteSchoolStop))
	h.mux.Handle("GET /api/v1/school/stops/{id}/passengers", h.withAuth(h.listSchoolStopPassengers))
	h.mux.Handle("PUT /api/v1/school/stops/{id}/passengers", h.withWrite(h.setSchoolStopPassengers))
	h.mux.Handle("GET /api/v1/school/assignments", h.withAuth(h.listSchoolAssignments))
	h.mux.Handle("POST /api/v1/school/assignments", h.withWrite(h.createSchoolAssignment))
	h.mux.Handle("GET /api/v1/school/assignments/{id}", h.withAuth(h.getSchoolAssignment))
	h.mux.Handle("PATCH /api/v1/school/assignments/{id}", h.withWrite(h.patchSchoolAssignment))
	h.mux.Handle("GET /api/v1/school/settings", h.withAuth(h.getSchoolSettings))
	h.mux.Handle("PATCH /api/v1/school/settings", h.withWrite(h.patchSchoolSettings))
	h.mux.Handle("GET /api/v1/school/safety", h.withAuth(h.listSchoolSafety))
	h.mux.Handle("GET /api/v1/school/calendar-exceptions", h.withAuth(h.listSchoolCalendarExceptions))
	h.mux.Handle("POST /api/v1/school/calendar-exceptions", h.withWrite(h.createSchoolCalendarException))
	h.mux.Handle("GET /api/v1/school/calendar-exceptions/{id}", h.withAuth(h.getSchoolCalendarException))
	h.mux.Handle("PATCH /api/v1/school/calendar-exceptions/{id}", h.withWrite(h.patchSchoolCalendarException))
	h.mux.Handle("DELETE /api/v1/school/calendar-exceptions/{id}", h.withWrite(h.deleteSchoolCalendarException))
	h.mux.Handle("GET /api/v1/school/reports/attendance", h.withAuth(h.listSchoolAttendanceReport))
	h.mux.Handle("GET /api/v1/school/reports/on-time", h.withAuth(h.listSchoolOnTimeReport))
	h.mux.Handle("POST /api/v1/school/runs/materialize", h.withWrite(h.materializeSchoolRuns))
	h.mux.Handle("GET /api/v1/school/runs", h.withAuth(h.listSchoolRuns))
	h.mux.Handle("GET /api/v1/school/runs/{id}", h.withAuth(h.getSchoolRun))
	h.mux.Handle("GET /api/v1/school/runs/{id}/board", h.withAuth(h.getSchoolRunBoard))
	h.mux.Handle("PATCH /api/v1/school/runs/{id}", h.withWrite(h.patchSchoolRun))
	h.mux.Handle("GET /api/v1/school/driver/me", h.withDriverWrite(h.getSchoolDriverMe))
	h.mux.Handle("GET /api/v1/school/driver/runs/today", h.withDriverWrite(h.listSchoolDriverRunsToday))
	h.mux.Handle("GET /api/v1/school/driver/runs/{id}", h.withDriverWrite(h.getSchoolDriverRun))
	h.mux.Handle("GET /api/v1/school/driver/runs/{id}/board", h.withDriverWrite(h.getSchoolDriverRunBoard))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/start", h.withDriverWrite(h.startSchoolDriverRun))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/complete", h.withDriverWrite(h.completeSchoolDriverRun))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/stops/{stopId}/arrive", h.withDriverWrite(h.arriveSchoolDriverStop))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/stops/{stopId}/depart", h.withDriverWrite(h.departSchoolDriverStop))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/attendance", h.withDriverWrite(h.recordSchoolDriverAttendance))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/attendance/batch", h.withDriverWrite(h.recordSchoolDriverAttendanceBatch))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/sos", h.withDriverWrite(h.raiseSchoolDriverSOS))
	h.mux.Handle("POST /api/v1/school/driver/runs/{id}/positions", h.withDriverWrite(h.postSchoolDriverPositions))
	h.mux.Handle("POST /api/v1/school/driver/push-tokens", h.withDriverWrite(h.registerSchoolDriverPushToken))
	h.mux.Handle("DELETE /api/v1/school/driver/push-tokens/{id}", h.withDriverWrite(h.unregisterSchoolDriverPushToken))
	h.mux.HandleFunc("POST /api/v1/school/parent/auth/magic-link/request", h.requestSchoolParentMagicLink)
	h.mux.HandleFunc("POST /api/v1/school/parent/auth/magic-link/verify", h.verifySchoolParentMagicLink)
	h.mux.Handle("GET /api/v1/school/parent/me", h.withParentAuth(h.getSchoolParentMe))
	h.mux.Handle("PATCH /api/v1/school/parent/me/preferences", h.withParentAuth(h.patchSchoolParentPreferences))
	h.mux.Handle("GET /api/v1/school/parent/students", h.withParentAuth(h.listSchoolParentStudents))
	h.mux.Handle("GET /api/v1/school/parent/students/{id}/today", h.withParentAuth(h.getSchoolParentStudentToday))
	h.mux.Handle("GET /api/v1/school/parent/students/{id}/live", h.withParentAuth(h.getSchoolParentStudentLive))
	h.mux.Handle("GET /api/v1/school/parent/students/{id}/live/stream", h.withParentAuth(h.streamSchoolParentStudentLive))
	h.mux.Handle("GET /api/v1/school/parent/students/{id}/attendance", h.withParentAuth(h.listSchoolParentStudentAttendance))
	h.mux.Handle("POST /api/v1/school/parent/push-tokens", h.withParentAuth(h.registerSchoolParentPushToken))
	h.mux.Handle("DELETE /api/v1/school/parent/push-tokens/{id}", h.withParentAuth(h.unregisterSchoolParentPushToken))

	h.mux.Handle("GET /api/v1/immobilize/requests", h.withAuth(h.listImmobilizeRequests))
	h.mux.Handle("POST /api/v1/immobilize/requests", h.withWrite(h.createImmobilizeRequest))
	h.mux.Handle("GET /api/v1/immobilize/requests/{id}", h.withAuth(h.getImmobilizeRequest))
	h.mux.Handle("POST /api/v1/immobilize/requests/{id}/approve", h.withWrite(h.approveImmobilizeRequest))
	h.mux.Handle("POST /api/v1/immobilize/requests/{id}/reject", h.withWrite(h.rejectImmobilizeRequest))
	h.mux.Handle("POST /api/v1/immobilize/requests/{id}/restore", h.withWrite(h.restoreImmobilizeRequest))
	h.mux.Handle("GET /api/v1/immobilize/policy", h.withAuth(h.getImmobilizePolicy))
	h.mux.Handle("PATCH /api/v1/immobilize/policy", h.withWrite(h.patchImmobilizePolicy))

	h.mux.Handle("GET /api/v1/branches", h.withAuth(h.listBranches))
	h.mux.Handle("POST /api/v1/branches", h.withAdmin(h.createBranch))
	h.mux.Handle("GET /api/v1/branches/{id}", h.withAuth(h.getBranch))
	h.mux.Handle("GET /api/v1/branches/{id}/return-eta", h.withAuth(h.getBranchReturnEta))
	h.mux.Handle("PATCH /api/v1/branches/{id}", h.withAdmin(h.patchBranch))
	h.mux.Handle("DELETE /api/v1/branches/{id}", h.withAdmin(h.deleteBranch))
	h.mux.Handle("GET /api/v1/branches/{id}/members", h.withAdmin(h.listBranchMembers))
	h.mux.Handle("PUT /api/v1/branches/{id}/members", h.withAdmin(h.setBranchMembers))
	h.mux.Handle("GET /api/v1/me/branches", h.withAuth(h.listMyBranches))

	h.mux.Handle("GET /api/v1/permissions", h.withAdmin(h.listPermissions))
	h.mux.Handle("GET /api/v1/roles", h.withAdmin(h.listRoles))
	h.mux.Handle("POST /api/v1/roles", h.withAdmin(h.createRole))
	h.mux.Handle("GET /api/v1/roles/{id}", h.withAdmin(h.getRole))
	h.mux.Handle("PATCH /api/v1/roles/{id}", h.withAdmin(h.patchRole))
	h.mux.Handle("DELETE /api/v1/roles/{id}", h.withAdmin(h.deleteRole))

	h.mux.Handle("GET /api/v1/maintenance/vendors", h.withAuth(h.listMaintenanceVendors))
	h.mux.Handle("POST /api/v1/maintenance/vendors", h.withWrite(h.createMaintenanceVendor))
	h.mux.Handle("PATCH /api/v1/maintenance/vendors/{id}", h.withWrite(h.patchMaintenanceVendor))
	h.mux.Handle("DELETE /api/v1/maintenance/vendors/{id}", h.withWrite(h.deleteMaintenanceVendor))
	h.mux.Handle("GET /api/v1/maintenance/templates", h.withAuth(h.listMaintenanceTemplates))
	h.mux.Handle("POST /api/v1/maintenance/templates", h.withWrite(h.createMaintenanceTemplate))
	h.mux.Handle("PATCH /api/v1/maintenance/templates/{id}", h.withWrite(h.patchMaintenanceTemplate))
	h.mux.Handle("DELETE /api/v1/maintenance/templates/{id}", h.withWrite(h.deleteMaintenanceTemplate))
	h.mux.Handle("POST /api/v1/maintenance/templates/{id}/materialize", h.withWrite(h.materializeMaintenanceTemplate))
	h.mux.Handle("GET /api/v1/maintenance/work-orders/{id}/lines", h.withAuth(h.listWorkOrderLines))
	h.mux.Handle("POST /api/v1/maintenance/work-orders/{id}/lines", h.withWrite(h.addWorkOrderLine))
	h.mux.Handle("DELETE /api/v1/maintenance/work-orders/{id}/lines/{lineId}", h.withWrite(h.deleteWorkOrderLine))
	h.mux.Handle("POST /api/v1/maintenance/work-orders/{id}/submit-approval", h.withWrite(h.submitWorkOrderApproval))
	h.mux.Handle("POST /api/v1/maintenance/work-orders/{id}/approve", h.withWrite(h.approveWorkOrder))
	h.mux.Handle("POST /api/v1/maintenance/work-orders/{id}/reject", h.withWrite(h.rejectWorkOrder))
	h.mux.Handle("GET /api/v1/maintenance/work-orders/{id}/attachments", h.withAuth(h.listWorkOrderAttachments))
	h.mux.Handle("POST /api/v1/maintenance/work-orders/{id}/attachments", h.withWrite(h.addWorkOrderAttachment))
	h.mux.Handle("GET /api/v1/maintenance/doc-types", h.withAuth(h.listComplianceDocTypes))
	h.mux.Handle("POST /api/v1/maintenance/doc-types", h.withWrite(h.createComplianceDocType))
	h.mux.Handle("PATCH /api/v1/maintenance/doc-types/{id}", h.withWrite(h.patchComplianceDocType))
	h.mux.Handle("DELETE /api/v1/maintenance/doc-types/{id}", h.withWrite(h.deleteComplianceDocType))
	h.mux.Handle("POST /api/v1/compliance/documents/{id}/verify", h.withWrite(h.verifyComplianceDoc))
	h.mux.Handle("GET /api/v1/maintenance/reminder-settings", h.withAuth(h.getMaintenanceReminders))
	h.mux.Handle("PATCH /api/v1/maintenance/reminder-settings", h.withWrite(h.patchMaintenanceReminders))
	h.mux.Handle("GET /api/v1/maintenance/pm-due", h.withAuth(h.listMaintenancePMDue))
	h.mux.Handle("GET /api/v1/maintenance/fault-triage", h.withAuth(h.listMaintenanceFaultTriage))
	h.mux.Handle("POST /api/v1/maintenance/fault-triage/work-orders", h.withWrite(h.createMaintenanceFaultWorkOrder))
	h.mux.Handle("GET /api/v1/analytics/maintenance-costs", h.withAuth(h.listMaintenanceCostRollup))
	h.mux.Handle("GET /api/v1/maintenance/hour-schedules", h.withAuth(h.listMaintenanceHourSchedules))
	h.mux.Handle("POST /api/v1/maintenance/hour-schedules", h.withWrite(h.createMaintenanceHourSchedule))
	h.mux.Handle("PATCH /api/v1/maintenance/hour-schedules/{id}", h.withWrite(h.patchMaintenanceHourSchedule))
	h.mux.Handle("DELETE /api/v1/maintenance/hour-schedules/{id}", h.withWrite(h.deleteMaintenanceHourSchedule))

	h.mux.Handle("PATCH /api/v1/auth/me/locale", h.withAuth(h.patchLocale))
	h.mux.Handle("GET /api/v1/ops/can-assign", h.withAuth(h.canAssignPreview))
	h.mux.Handle("GET /api/v1/dvir/templates", h.withAuth(h.listDVIRTemplates))
	h.mux.Handle("POST /api/v1/dvir", h.withDriverWrite(h.submitDVIR))
	h.mux.Handle("GET /api/v1/fuel-logs", h.withAuth(h.listFuelLogs))
	h.mux.Handle("POST /api/v1/fuel-logs", h.withDriverWrite(h.createFuelLog))
	h.mux.Handle("GET /api/v1/fuel-logs/{id}/receipt", h.withAuth(h.getFuelLogReceipt))
	h.mux.Handle("GET /api/v1/driver-shifts", h.withAuth(h.listDriverShifts))
	h.mux.Handle("POST /api/v1/driver-shifts", h.withDriverWrite(h.createDriverShift))

	h.mux.Handle("GET /api/v1/devices", h.withAuthEnt(billing.EntitlementFleet, h.listDevices))
	h.mux.Handle("POST /api/v1/devices", h.withWriteEnt(billing.EntitlementFleet, h.createDevice))
	h.mux.Handle("GET /api/v1/devices/{id}", h.withAuthEnt(billing.EntitlementFleet, h.getDevice))
	h.mux.Handle("DELETE /api/v1/devices/{id}", h.withWriteEnt(billing.EntitlementFleet, h.deleteDevice))
	h.mux.Handle("POST /api/v1/devices/{id}/restore", h.withAdminEnt(billing.EntitlementFleet, h.restoreDevice))
	h.mux.Handle("POST /api/v1/devices/{id}/configure", h.withWriteEnt(billing.EntitlementFleet, h.configureDevice))
	h.mux.Handle("POST /api/v1/devices/{id}/reboot", h.withWriteEnt(billing.EntitlementFleet, h.rebootDevice))
	h.mux.Handle("POST /api/v1/devices/{id}/assign", h.withWriteEnt(billing.EntitlementFleet, h.assignDevice))
	h.mux.Handle("POST /api/v1/devices/{id}/unassign", h.withWriteEnt(billing.EntitlementFleet, h.unassignDevice))
	h.mux.Handle("GET /api/v1/devices/{id}/assignments", h.withAuthEnt(billing.EntitlementFleet, h.listDeviceAssignments))

	h.mux.Handle("GET /api/v1/alerts", h.withAuthEnt(billing.EntitlementAlerts, h.listAlerts))
	h.mux.Handle("POST /api/v1/alerts/bulk-acknowledge", h.withWriteEnt(billing.EntitlementAlerts, h.bulkAcknowledgeAlerts))
	h.mux.Handle("POST /api/v1/alerts/bulk-resolve", h.withWriteEnt(billing.EntitlementAlerts, h.bulkResolveAlerts))
	h.mux.Handle("GET /api/v1/alerts/{id}", h.withAuthEnt(billing.EntitlementAlerts, h.getAlert))
	h.mux.Handle("POST /api/v1/alerts/{id}/acknowledge", h.withWriteEnt(billing.EntitlementAlerts, h.ackAlert))
	h.mux.Handle("POST /api/v1/alerts/{id}/resolve", h.withWriteEnt(billing.EntitlementAlerts, h.resolveAlert))
	h.mux.Handle("POST /api/v1/alerts/{id}/assign", h.withWriteEnt(billing.EntitlementAlerts, h.assignAlert))
	h.mux.Handle("PATCH /api/v1/alerts/{id}/notes", h.withWriteEnt(billing.EntitlementAlerts, h.patchAlertNotes))

	h.mux.Handle("GET /api/v1/trips", h.withAuthEnt(billing.EntitlementTrips, h.listTrips))
	h.mux.Handle("GET /api/v1/trips/{id}", h.withAuthEnt(billing.EntitlementTrips, h.getTrip))
	h.mux.Handle("GET /api/v1/trips/{id}/route", h.withAuthEnt(billing.EntitlementTrips, h.getTripRoute))
	h.mux.Handle("GET /api/v1/trips/{id}/events", h.withAuthEnt(billing.EntitlementTrips, h.listTripEvents))
	h.mux.Handle("GET /api/v1/trips/{id}/series", h.withAuthEnt(billing.EntitlementTrips, h.getTripSeries))

	h.mux.Handle("GET /api/v1/geofences", h.withAuthEnt(billing.EntitlementFleet, h.listGeofences))
	h.mux.Handle("POST /api/v1/geofences", h.withWriteEnt(billing.EntitlementFleet, h.createGeofence))
	h.mux.Handle("GET /api/v1/geofences/{id}", h.withAuthEnt(billing.EntitlementFleet, h.getGeofence))
	h.mux.Handle("PATCH /api/v1/geofences/{id}", h.withWriteEnt(billing.EntitlementFleet, h.updateGeofence))
	h.mux.Handle("DELETE /api/v1/geofences/{id}", h.withWriteEnt(billing.EntitlementFleet, h.deleteGeofence))
	h.mux.Handle("POST /api/v1/geofences/{id}/restore", h.withAdminEnt(billing.EntitlementFleet, h.restoreGeofence))
	h.mux.Handle("PATCH /api/v1/geofences/{id}/active", h.withWriteEnt(billing.EntitlementFleet, h.setGeofenceActive))

	h.mux.Handle("GET /api/v1/alert-rules", h.withAuthEnt(billing.EntitlementAlerts, h.listAlertRules))
	h.mux.Handle("POST /api/v1/alert-rules", h.withWriteEnt(billing.EntitlementAlerts, h.createAlertRule))
	h.mux.Handle("PATCH /api/v1/alert-rules/{id}", h.withWriteEnt(billing.EntitlementAlerts, h.updateAlertRule))
	h.mux.Handle("DELETE /api/v1/alert-rules/{id}", h.withWriteEnt(billing.EntitlementAlerts, h.deleteAlertRule))

	h.mux.Handle("GET /api/v1/drivers", h.withAuth(h.listDrivers))
	h.mux.Handle("POST /api/v1/drivers", h.withWrite(h.createDriver))
	h.mux.Handle("GET /api/v1/drivers/reminder-settings", h.withAuth(h.getDriverReminders))
	h.mux.Handle("PATCH /api/v1/drivers/reminder-settings", h.withWrite(h.patchDriverReminders))
	h.mux.Handle("GET /api/v1/drivers/{id}", h.withAuth(h.getDriver))
	h.mux.Handle("PATCH /api/v1/drivers/{id}", h.withWrite(h.updateDriver))
	h.mux.Handle("DELETE /api/v1/drivers/{id}", h.withWrite(h.deleteDriver))
	h.mux.Handle("POST /api/v1/drivers/{id}/restore", h.withAdmin(h.restoreDriver))
	h.mux.Handle("POST /api/v1/drivers/{id}/assign-vehicle", h.withWrite(h.assignDriverVehicle))
	h.mux.Handle("PUT /api/v1/drivers/{id}/photo", h.withWrite(h.putDriverPhoto))
	h.mux.Handle("DELETE /api/v1/drivers/{id}/photo", h.withWrite(h.deleteDriverPhoto))
	h.mux.Handle("GET /api/v1/drivers/{id}/messages", h.withAuth(h.listDriverMessages))
	h.mux.Handle("POST /api/v1/drivers/{id}/messages", h.withDriverWrite(h.createDriverMessage))
	h.mux.Handle("GET /api/v1/drivers/{id}/documents", h.withAuth(h.listDriverDocuments))
	h.mux.Handle("POST /api/v1/drivers/{id}/documents", h.withWrite(h.createDriverDocument))
	h.mux.Handle("GET /api/v1/drivers/{id}/documents/{docId}/download", h.withAuth(h.downloadDriverDocument))
	h.mux.Handle("DELETE /api/v1/drivers/{id}/documents/{docId}", h.withWrite(h.deleteDriverDocument))
	h.mux.Handle("GET /api/v1/drivers/{id}/training", h.withAuth(h.listDriverTraining))
	h.mux.Handle("POST /api/v1/drivers/{id}/training", h.withWrite(h.createDriverTraining))
	h.mux.Handle("PATCH /api/v1/drivers/{id}/training/{trainingId}", h.withWrite(h.patchDriverTraining))
	h.mux.Handle("DELETE /api/v1/drivers/{id}/training/{trainingId}", h.withWrite(h.deleteDriverTraining))
	h.mux.Handle("GET /api/v1/drivers/{id}/incidents", h.withAuth(h.listDriverIncidents))
	h.mux.Handle("POST /api/v1/drivers/{id}/incidents", h.withWrite(h.createDriverIncident))
	h.mux.Handle("PATCH /api/v1/drivers/{id}/incidents/{incidentId}", h.withWrite(h.patchDriverIncident))
	h.mux.Handle("DELETE /api/v1/drivers/{id}/incidents/{incidentId}", h.withWrite(h.deleteDriverIncident))
	h.mux.Handle("GET /api/v1/drivers/{id}/safety", h.withAuth(h.getDriverSafety))
	h.mux.Handle("GET /api/v1/drivers/{id}/safety/history", h.withAuth(h.getDriverSafetyHistory))
	h.mux.Handle("GET /api/v1/safety/summary", h.withAuth(h.getSafetyFleetSummary))
	h.mux.Handle("GET /api/v1/coaching", h.withAuth(h.listCoaching))
	h.mux.Handle("POST /api/v1/coaching", h.withWrite(h.createCoaching))
	h.mux.Handle("PATCH /api/v1/coaching/{id}", h.withWrite(h.patchCoaching))
	h.mux.Handle("POST /api/v1/driver-messages/{id}/read", h.withDriverWrite(h.markDriverMessageRead))

	h.mux.Handle("GET /api/v1/assets", h.withAuthEnt(billing.EntitlementFleet, h.listAssets))
	h.mux.Handle("POST /api/v1/assets", h.withWriteEnt(billing.EntitlementFleet, h.createAsset))
	h.mux.Handle("GET /api/v1/assets/{id}", h.withAuthEnt(billing.EntitlementFleet, h.getAsset))
	h.mux.Handle("PATCH /api/v1/assets/{id}", h.withWriteEnt(billing.EntitlementFleet, h.updateAsset))
	h.mux.Handle("DELETE /api/v1/assets/{id}", h.withWriteEnt(billing.EntitlementFleet, h.deleteAsset))
	h.mux.Handle("POST /api/v1/assets/{id}/restore", h.withAdminEnt(billing.EntitlementFleet, h.restoreAsset))
	h.mux.Handle("PUT /api/v1/assets/{id}/photo", h.withWriteEnt(billing.EntitlementFleet, h.putAssetPhoto))
	h.mux.Handle("DELETE /api/v1/assets/{id}/photo", h.withWriteEnt(billing.EntitlementFleet, h.deleteAssetPhoto))

	h.mux.Handle("GET /api/v1/vehicle-classes", h.withAuth(h.listVehicleClasses))
	h.mux.Handle("POST /api/v1/vehicle-classes", h.withWrite(h.createVehicleClass))
	h.mux.Handle("PATCH /api/v1/vehicle-classes/{id}", h.withWrite(h.updateVehicleClass))
	h.mux.Handle("DELETE /api/v1/vehicle-classes/{id}", h.withWrite(h.deleteVehicleClass))

	h.mux.Handle("GET /api/v1/vehicle-groups", h.withAuth(h.listVehicleGroups))
	h.mux.Handle("POST /api/v1/vehicle-groups", h.withWrite(h.createVehicleGroup))
	h.mux.Handle("PATCH /api/v1/vehicle-groups/{id}", h.withWrite(h.updateVehicleGroup))
	h.mux.Handle("DELETE /api/v1/vehicle-groups/{id}", h.withWrite(h.deleteVehicleGroup))

	h.mux.Handle("GET /api/v1/co-pairs", h.withAuth(h.listCoPairs))
	h.mux.Handle("POST /api/v1/co-pairs", h.withWrite(h.createCoPair))
	h.mux.Handle("PATCH /api/v1/co-pairs/{id}", h.withWrite(h.updateCoPair))

	h.mux.Handle("GET /api/v1/maintenance", h.withAuth(h.listWorkOrders))
	h.mux.Handle("GET /api/v1/work-orders", h.withAuth(h.listWorkOrders))
	h.mux.Handle("POST /api/v1/work-orders", h.withWrite(h.createWorkOrder))
	h.mux.Handle("GET /api/v1/work-orders/{id}", h.withAuth(h.getWorkOrder))
	h.mux.Handle("PATCH /api/v1/work-orders/{id}", h.withWrite(h.updateWorkOrder))
	h.mux.Handle("DELETE /api/v1/work-orders/{id}", h.withWrite(h.deleteWorkOrder))
	h.mux.Handle("POST /api/v1/work-orders/{id}/restore", h.withAdmin(h.restoreWorkOrder))

	h.mux.Handle("GET /api/v1/sites", h.withAuth(h.listSites))
	h.mux.Handle("POST /api/v1/sites", h.withWrite(h.createSite))
	h.mux.Handle("GET /api/v1/sites/{id}", h.withAuth(h.getSite))
	h.mux.Handle("PATCH /api/v1/sites/{id}", h.withWrite(h.updateSite))
	h.mux.Handle("DELETE /api/v1/sites/{id}", h.withWrite(h.deleteSite))
	h.mux.Handle("POST /api/v1/sites/{id}/restore", h.withAdmin(h.restoreSite))

	h.mux.Handle("GET /api/v1/retention-settings", h.withAdmin(h.getRetentionSettings))
	h.mux.Handle("PATCH /api/v1/retention-settings", h.withAdmin(h.patchRetentionSettings))

	h.mux.Handle("GET /api/v1/compliance/documents", h.withAuth(h.listComplianceDocs))
	h.mux.Handle("POST /api/v1/compliance/documents", h.withWrite(h.createComplianceDoc))
	h.mux.Handle("GET /api/v1/compliance/documents/{id}/download", h.withAuth(h.downloadComplianceDoc))
	h.mux.Handle("GET /api/v1/compliance/ifta/crossings", h.withAuth(h.listIftaCrossings))
	h.mux.Handle("GET /api/v1/compliance/filings", h.withAuth(h.listComplianceFilings))
	h.mux.Handle("POST /api/v1/compliance/filings", h.withWrite(h.createComplianceFiling))
	h.mux.Handle("POST /api/v1/compliance/filings/{id}/package", h.withWrite(h.packageComplianceFiling))
	h.mux.Handle("POST /api/v1/compliance/filings/{id}/submit", h.withWrite(h.submitComplianceFiling))
	h.mux.Handle("POST /api/v1/compliance/filings/{id}/archive", h.withWrite(h.archiveComplianceFiling))
	h.mux.Handle("GET /api/v1/compliance/filings/{id}/download", h.withAuth(h.downloadComplianceFiling))
	h.mux.Handle("GET /api/v1/compliance/workspace/summary", h.withAuth(h.complianceWorkspaceSummary))
	h.mux.Handle("GET /api/v1/compliance/workspace/expiring", h.withAuth(h.complianceWorkspaceExpiring))
	h.mux.Handle("GET /api/v1/compliance/workspace/drivers/{id}/qualification-file", h.withAuth(h.complianceWorkspaceDQF))
	h.mux.Handle("GET /api/v1/compliance/workspace/inspection-readiness", h.withAuth(h.complianceWorkspaceInspectionReadiness))

	h.mux.Handle("GET /api/v1/integrations/hub/summary", h.withAuth(h.integrationHubSummary))
	h.mux.Handle("GET /api/v1/integrations/api-key-templates", h.withAuth(h.integrationApiKeyTemplates))
	h.mux.Handle("GET /api/v1/integrations/hub/partner-guide", h.withAuth(h.integrationPartnerGuide))
	h.mux.Handle("GET /api/v1/integrations/hub/import-jobs", h.withAuth(h.integrationImportJobs))
	h.mux.Handle("POST /api/v1/webhooks/{id}/deliveries/{deliveryId}/retry", h.withWrite(h.retryWebhookDelivery))

	h.mux.Handle("GET /api/v1/webhooks", h.withAuth(h.listWebhooks))
	h.mux.Handle("POST /api/v1/webhooks", h.withWrite(h.createWebhook))
	h.mux.Handle("GET /api/v1/webhooks/{id}", h.withAuth(h.getWebhook))
	h.mux.Handle("PATCH /api/v1/webhooks/{id}", h.withWrite(h.updateWebhook))
	h.mux.Handle("DELETE /api/v1/webhooks/{id}", h.withWrite(h.deleteWebhook))
	h.mux.Handle("GET /api/v1/webhooks/{id}/deliveries", h.withAuth(h.listWebhookDeliveries))

	h.mux.Handle("GET /api/v1/device-models", h.withAuth(h.listDeviceModels))
	h.mux.Handle("POST /api/v1/device-models", h.withWrite(h.createDeviceModel))
	h.mux.Handle("PATCH /api/v1/device-models/{id}", h.withWrite(h.updateDeviceModel))
	h.mux.Handle("DELETE /api/v1/device-models/{id}", h.withWrite(h.deleteDeviceModel))

	h.mux.Handle("GET /api/v1/firmware", h.withAuth(h.listFirmware))
	h.mux.Handle("POST /api/v1/firmware", h.withWrite(h.createFirmware))

	h.mux.Handle("GET /api/v1/ota/campaigns", h.withAuth(h.listOtaCampaigns))
	h.mux.Handle("POST /api/v1/ota/campaigns", h.withWrite(h.createOtaCampaign))
	h.mux.Handle("GET /api/v1/ota/campaigns/{id}", h.withAuth(h.getOtaCampaign))
	h.mux.Handle("GET /api/v1/ota/campaigns/{id}/devices", h.withAuth(h.listOtaCampaignDevices))
	h.mux.Handle("POST /api/v1/ota/campaigns/{id}/start", h.withWrite(h.startOtaCampaign))
	h.mux.Handle("POST /api/v1/ota/campaigns/{id}/pause", h.withWrite(h.pauseOtaCampaign))
	h.mux.Handle("POST /api/v1/ota/campaigns/{id}/resume", h.withWrite(h.resumeOtaCampaign))
	h.mux.Handle("POST /api/v1/ota/campaigns/{id}/cancel", h.withWrite(h.cancelOtaCampaign))
	h.mux.Handle("POST /api/v1/ota/campaigns/{id}/retry-failed", h.withWrite(h.retryFailedOtaCampaign))
	h.mux.Handle("POST /api/v1/ota/campaigns/{id}/duplicate", h.withWrite(h.duplicateOtaCampaign))

	h.mux.Handle("GET /api/v1/users", h.withAdmin(h.listOrgUsers))
	h.mux.Handle("POST /api/v1/users", h.withAdmin(h.createOrgUser))
	h.mux.Handle("PATCH /api/v1/users/{id}", h.withAdmin(h.updateOrgUser))

	h.mux.Handle("GET /api/v1/api-keys", h.withAdmin(h.listApiKeys))
	h.mux.Handle("POST /api/v1/api-keys", h.withAdmin(h.createApiKey))
	h.mux.Handle("POST /api/v1/api-keys/{id}/rotate", h.withAdmin(h.rotateApiKey))
	h.mux.Handle("POST /api/v1/api-keys/{id}/revoke", h.withAdmin(h.revokeApiKey))

	h.mux.Handle("GET /api/v1/audit", h.withAdmin(h.listAudit))

	h.mux.Handle("GET /api/v1/governance/break-glass", h.withAdmin(h.listBreakGlass))
	h.mux.Handle("POST /api/v1/governance/break-glass", h.withAdmin(h.createBreakGlass))
	h.mux.Handle("GET /api/v1/governance/break-glass/{id}", h.withAdmin(h.getBreakGlass))
	h.mux.Handle("POST /api/v1/governance/break-glass/{id}/revoke", h.withAdmin(h.revokeBreakGlass))
	h.mux.Handle("GET /api/v1/governance/trust-summary", h.withAdmin(h.governanceTrustSummary))

	h.mux.Handle("GET /api/v1/notifications", h.withAuth(h.listNotifications))
	h.mux.Handle("GET /api/v1/notifications/unread-count", h.withAuth(h.unreadNotificationCount))
	h.mux.Handle("POST /api/v1/notifications/read-all", h.withAuth(h.markAllNotificationsRead))
	h.mux.Handle("POST /api/v1/notifications/{id}/read", h.withAuth(h.markNotificationRead))

	h.mux.Handle("GET /api/v1/feature-flags", h.withAuth(h.listFeatureFlags))
	h.mux.Handle("POST /api/v1/feature-flags", h.withAdmin(h.createFeatureFlag))
	h.mux.Handle("PATCH /api/v1/feature-flags/{id}", h.withAdmin(h.updateFeatureFlag))
	h.mux.Handle("DELETE /api/v1/feature-flags/{id}", h.withAdmin(h.deleteFeatureFlag))

	h.mux.Handle("GET /api/v1/gdpr/requests", h.withAdmin(h.listGdprRequests))
	h.mux.Handle("POST /api/v1/gdpr/requests", h.withAdmin(h.createGdprRequest))
	h.mux.Handle("GET /api/v1/gdpr/requests/{id}/download", h.withAdmin(h.downloadGdprRequest))

	h.mux.Handle("GET /api/v1/sso/connections", h.withAdmin(h.listSsoConnections))
	h.mux.Handle("POST /api/v1/sso/connections", h.withAdmin(h.createSsoConnection))
	h.mux.Handle("PATCH /api/v1/sso/connections/{id}", h.withAdmin(h.updateSsoConnection))
	h.mux.Handle("DELETE /api/v1/sso/connections/{id}", h.withAdmin(h.deleteSsoConnection))
	h.mux.Handle("POST /api/v1/sso/connections/{id}/test", h.withAdmin(h.testSsoConnection))
	h.mux.Handle("POST /api/v1/sso/connections/{id}/sync", h.withAdmin(h.syncSsoConnection))
	h.mux.Handle("POST /api/v1/sso/connections/{id}/scim-token", h.withAdmin(h.rotateScimToken))

	h.mux.Handle("GET /api/v1/scim/v2/Users", h.withScimAuth(h.scimListUsers))
	h.mux.Handle("POST /api/v1/scim/v2/Users", h.withScimAuth(h.scimCreateUser))
	h.mux.Handle("GET /api/v1/scim/v2/Users/{id}", h.withScimAuth(h.scimGetUser))
	h.mux.Handle("PUT /api/v1/scim/v2/Users/{id}", h.withScimAuth(h.scimReplaceUser))
	h.mux.Handle("PATCH /api/v1/scim/v2/Users/{id}", h.withScimAuth(h.scimPatchUser))
	h.mux.Handle("DELETE /api/v1/scim/v2/Users/{id}", h.withScimAuth(h.scimDeleteUser))

	h.mux.Handle("POST /api/v1/exports", h.withWrite(h.createExport))
	h.mux.Handle("GET /api/v1/exports/{id}", h.withAuth(h.getExport))
	h.mux.Handle("GET /api/v1/exports/{id}/download", h.withAuth(h.downloadExport))

	h.mux.Handle("GET /api/v1/admin/dlq", h.withAdmin(h.listDLQ))
	h.mux.Handle("POST /api/v1/admin/dlq/{id}/replay", h.withAdmin(h.replayDLQ))
	h.mux.Handle("POST /api/v1/admin/dlq/{id}/discard", h.withAdmin(h.discardDLQ))

	h.registerPlatformRoutes()
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "ostoul-api",
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	if h.deps.ReadyCheck != nil {
		if err := h.deps.ReadyCheck(r.Context()); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status":  "not_ready",
				"service": "ostoul-api",
				"error":   "database unavailable",
				"time":    time.Now().UTC().Format(time.RFC3339),
			})
			return
		}
	}
	body := map[string]any{
		"status":  "ready",
		"service": "ostoul-api",
		"time":    time.Now().UTC().Format(time.RFC3339),
	}
	// Soft OSRM status: never fails readiness when routing is down.
	if routing.Enabled(h.deps.Routing) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()
		body["routing"] = map[string]any{
			"configured": true,
			"healthy":    h.deps.Routing.Healthy(pingCtx),
		}
	} else {
		body["routing"] = map[string]any{"configured": false}
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}

func (h *Handler) withAuth(next http.HandlerFunc) http.Handler {
	return h.require(auth.PermRead, next)
}

func (h *Handler) withWrite(next http.HandlerFunc) http.Handler {
	return h.require(auth.PermWrite, next)
}

// withDriverWrite allows Drivers on driver-safe mutation routes (own jobs, POD, DVIR, etc.).
func (h *Handler) withDriverWrite(next http.HandlerFunc) http.Handler {
	return h.require(auth.PermDriverWrite, next)
}

func (h *Handler) withAdmin(next http.HandlerFunc) http.Handler {
	return h.require(auth.PermAdmin, next)
}

// expandPrincipalRoles maps custom role ids onto synthetic built-ins for coarse RBAC
// and applies tenant-scoped break-glass elevation (COMP-12).
func (h *Handler) expandPrincipalRoles(ctx context.Context, p auth.Principal) auth.Principal {
	if h.deps.Roles != nil && len(p.Roles) > 0 {
		out := make([]string, 0, len(p.Roles)+1)
		for _, role := range p.Roles {
			nr := auth.NormalizeRole(role)
			switch nr {
			case auth.RoleAdmin, auth.RoleDispatcher, auth.RoleManager, auth.RoleViewer, auth.RoleDriver,
				auth.RoleAPIKeyRead, auth.RoleAPIKeyWrite, auth.RoleAPIKeyAdmin:
				out = append(out, nr)
				continue
			}
			perms, err := h.deps.Roles.ResolvePermissions(ctx, p.TenantID, role)
			if err != nil || len(perms) == 0 {
				out = append(out, role)
				continue
			}
			out = append(out, expandCustomRoleForRBAC(perms)...)
			// Keep original id so requireCapability can resolve fine-grained keys.
			out = append(out, role)
		}
		p.Roles = out
	}
	if h.deps.Governance != nil && p.UserID != "" && p.TenantID != "" {
		if grant, ok, err := h.deps.Governance.ActiveGrantForUser(ctx, p.TenantID, p.UserID); err == nil && ok {
			p.BreakGlassGrantID = grant.ID
			// Prepend Admin so coarse PermAdmin/PermWrite succeed while elevated.
			p.Roles = append([]string{auth.RoleAdmin}, p.Roles...)
		}
	}
	return p
}

func (h *Handler) require(perm auth.Permission, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(r.Header.Get("X-Api-Key"))
		if token == "" {
			token = bearer(r.Header.Get("Authorization"))
		}
		if token == "" && r.URL.Path == "/api/v1/ws/fleet" {
			token = bearerFromWSProtocols(r.Header.Get("Sec-WebSocket-Protocol"))
		}
		if token == "" {
			// Query JWT only on stream/WS paths; org fleet gated by env (IPC W3).
			token = h.takeQueryAccessToken(w, r)
		}
		p, err := h.deps.Auth.Authenticate(r.Context(), token)
		if err != nil {
			httpx.WriteError(w, apperr.Unauthorized(""))
			return
		}
		if p.TenantID == "" {
			httpx.WriteError(w, apperr.Unauthorized("tenant required"))
			return
		}
		if hint := httpx.TenantIDFromHeader(r); hint != "" {
			p, err = applyTenantOverride(r.Context(), h.deps.Membership, p, hint)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		// Prefer X-Org-Id (fetch SSE). ?org= remains for WS / legacy EventSource.
		if org := strings.TrimSpace(r.URL.Query().Get("org")); org != "" {
			p, err = applyTenantOverride(r.Context(), h.deps.Membership, p, org)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		p = h.expandPrincipalRoles(r.Context(), p)
		if !auth.HasPermission(p.Roles, perm) {
			httpx.WriteError(w, apperr.Forbidden(""))
			return
		}
		ctx := auth.WithPrincipal(r.Context(), p)
		r = r.WithContext(ctx)
		if !h.requireActiveSubscription(w, r) {
			return
		}
		next(w, r)
	})
}

// applyTenantOverride switches the principal to hint when the user is a member.
// Mismatched or unauthorized org hints return 403 (never silently ignored).
func applyTenantOverride(ctx context.Context, membership auth.UserLookup, p auth.Principal, hint string) (auth.Principal, error) {
	hint = strings.TrimSpace(hint)
	if hint == "" || hint == p.TenantID {
		return p, nil
	}
	if strings.HasPrefix(p.UserID, "apikey:") {
		return p, apperr.Forbidden("api keys cannot switch organization")
	}
	if membership == nil {
		return p, apperr.Forbidden("organization switch unavailable")
	}
	role, ok, err := membership.HasMembership(ctx, p.UserID, hint)
	if err != nil {
		return p, apperr.Internal("membership check failed", err)
	}
	if !ok {
		return p, apperr.Forbidden("not a member of organization")
	}
	p.TenantID = hint
	if role != "" {
		p.Roles = []string{auth.NormalizeRole(role)}
	}
	return p, nil
}

func bearer(h string) string {
	const p = "Bearer "
	if strings.HasPrefix(h, p) {
		return strings.TrimSpace(h[len(p):])
	}
	return ""
}

// bearerFromWSProtocols reads bearer.<jwt> from Sec-WebSocket-Protocol (browser WS
// cannot set Authorization on the handshake).
func bearerFromWSProtocols(header string) string {
	const prefix = "bearer."
	for _, part := range strings.Split(header, ",") {
		p := strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(p), prefix) {
			return strings.TrimSpace(p[len(prefix):])
		}
	}
	return ""
}

const queryAccessTokenWarn = "query-access-token-deprecated; use Authorization or Sec-WebSocket-Protocol"

func isOrgStreamQueryPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/stream/") || path == "/api/v1/ws/fleet"
}

func isSchoolParentStreamQueryPath(path string) bool {
	// Parent live SSE (EventSource cannot set Authorization) — temporary IPC W3 exception.
	return strings.HasSuffix(path, "/live/stream") && strings.Contains(path, "/school/parent/students/")
}

func allowsQueryAccessToken(path string) bool {
	return isOrgStreamQueryPath(path) || isSchoolParentStreamQueryPath(path)
}

// orgQueryAccessTokenAllowed is false in production; otherwise honors AllowQueryAccessToken
// (default true only in development).
func (h *Handler) orgQueryAccessTokenAllowed() bool {
	if strings.EqualFold(strings.TrimSpace(h.deps.Env), "production") {
		return false
	}
	return h.deps.AllowQueryAccessToken
}

func (h *Handler) incQueryTokenMetric(name, kind string) {
	if h.deps.Metrics == nil {
		return
	}
	h.deps.Metrics.Inc(name, map[string]string{"kind": kind})
}

// takeQueryAccessToken returns ?access_token= when the path and env gate allow it.
// Rejected org query JWTs increment auth_query_token_rejected_total and return "".
func (h *Handler) takeQueryAccessToken(w http.ResponseWriter, r *http.Request) string {
	q := strings.TrimSpace(r.URL.Query().Get("access_token"))
	if q == "" || !allowsQueryAccessToken(r.URL.Path) {
		return ""
	}
	if isSchoolParentStreamQueryPath(r.URL.Path) {
		h.incQueryTokenMetric("auth_query_token_accepted_total", "school_parent")
		return q
	}
	if !h.orgQueryAccessTokenAllowed() {
		h.incQueryTokenMetric("auth_query_token_rejected_total", "org")
		return ""
	}
	h.incQueryTokenMetric("auth_query_token_accepted_total", "org")
	w.Header().Set("X-Ostoul-Warn", queryAccessTokenWarn)
	return q
}

func tenant(r *http.Request) (string, error) {
	return tenants.Require(r.Context())
}

func (h *Handler) refreshSession(w http.ResponseWriter, r *http.Request) {
	if h.deps.AuthSvc == nil {
		httpx.WriteError(w, apperr.Unavailable("refresh tokens are not configured"))
		return
	}
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeJSONOptional(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	raw := refreshTokenFromRequest(r, body.RefreshToken)
	if raw == "" {
		httpx.WriteError(w, apperr.Validation("refreshToken is required", apperr.FieldIssue{Field: "refreshToken", Issue: "required"}))
		return
	}
	if !h.allowAuthAttempt(w, r, "refresh") {
		return
	}
	tok, user, err := h.deps.AuthSvc.RefreshSession(r.Context(), raw)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAuditAs(r, user.TenantID, user.Email, "auth.refresh", user.UserID)
	h.writeAuthSession(w, http.StatusOK, tok, user, nil)
}

func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	if !h.deps.SignupEnabled || h.deps.Signup == nil {
		httpx.WriteError(w, apperr.Forbidden("signup is disabled"))
		return
	}
	var body struct {
		OrgName     string `json:"orgName"`
		Email       string `json:"email"`
		Name        string `json:"name"`
		Password    string `json:"password"`
		AcceptTerms bool   `json:"acceptTerms"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !body.AcceptTerms {
		httpx.WriteError(w, apperr.Validation(
			"terms and privacy acceptance is required",
			apperr.FieldIssue{Field: "acceptTerms", Issue: "required"},
		))
		return
	}
	if !h.allowAuthAttempt(w, r, body.Email) {
		return
	}
	ip := r.RemoteAddr
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		ip = strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	res, err := h.deps.Signup(r.Context(), bootstrap.SignupRequest{
		TenantName:  body.OrgName,
		Email:       body.Email,
		Name:        body.Name,
		Password:    body.Password,
		AcceptTerms: true,
		ClientIP:    ip,
		UserAgent:   r.Header.Get("User-Agent"),
	})
	if err != nil {
		// Account may exist with verification pending — still surface the error.
		if res.RequiresEmailVerification && res.UserID != "" && apperr.IsUnavailable(err) {
			httpx.WriteJSON(w, http.StatusCreated, map[string]any{
				"requiresEmailVerification": true,
				"email":                     res.Email,
				"user": map[string]any{
					"userId":   res.UserID,
					"tenantId": res.TenantID,
					"email":    res.Email,
				},
				"warning": err.Error(),
			})
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if res.RequiresEmailVerification {
		httpx.WriteJSON(w, http.StatusCreated, map[string]any{
			"requiresEmailVerification": true,
			"email":                     res.Email,
			"user": map[string]any{
				"userId":   res.UserID,
				"tenantId": res.TenantID,
				"email":    res.Email,
			},
		})
		return
	}
	if h.deps.AuthSvc == nil {
		httpx.WriteError(w, apperr.Internal("auth service unavailable", nil))
		return
	}
	tok, user, err := h.deps.AuthSvc.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writeAuthSession(w, http.StatusCreated, tok, user, map[string]any{
		"requiresEmailVerification": false,
	})
}

// allowAuthAttempt enforces login/SSO rate limits (IP and optional IP+email).
func (h *Handler) allowAuthAttempt(w http.ResponseWriter, r *http.Request, email string) bool {
	if h.deps.AuthLoginLimiter == nil {
		return true
	}
	ip := clientIP(r)
	if !h.deps.AuthLoginLimiter.Allow("ip:" + ip) {
		writeRateLimited(w)
		return false
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email != "" && !h.deps.AuthLoginLimiter.Allow("ipemail:"+ip+":"+email) {
		writeRateLimited(w)
		return false
	}
	return true
}

func writeRateLimited(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusTooManyRequests, apperr.Envelope{
		Error: apperr.New(apperr.CodeUnavailable, "rate limit exceeded", true),
	})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, err := h.deps.AuthSvc.Me(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prefs := notifications.Prefs{}
	providers := notifications.Providers{}
	vapidKey := ""
	if h.deps.Notifications != nil {
		providers = h.deps.Notifications.Providers()
		vapidKey = h.deps.Notifications.VAPIDPublicKey()
		if pr, err := h.deps.Notifications.GetPrefs(r.Context(), p.UserID); err == nil {
			prefs = pr
		}
	}
	mfaEnabled := false
	if h.deps.AuthSvc != nil {
		if on, err := h.deps.AuthSvc.MFAEnabled(r.Context(), p.UserID); err == nil {
			mfaEnabled = on
		}
	}
	out := map[string]any{
		"user":              p,
		"roles":             p.Roles,
		"notificationPrefs": prefs,
		"providers":         providers,
		"mfaEnabled":        mfaEnabled,
	}
	if vapidKey != "" {
		out["vapidPublicKey"] = vapidKey
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchNotificationPrefs(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	var body struct {
		Email   *bool `json:"email"`
		SMS     *bool `json:"sms"`
		WebPush *bool `json:"webpush"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json"))
		return
	}
	prefs, err := h.deps.Notifications.GetPrefs(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.Email != nil {
		prefs.Email = *body.Email
	}
	if body.SMS != nil {
		prefs.SMS = *body.SMS
	}
	if body.WebPush != nil {
		prefs.WebPush = *body.WebPush
	}
	if err := h.deps.Notifications.UpdatePrefs(r.Context(), p.UserID, prefs); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, prefs)
}

func (h *Handler) registerWebPush(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		UserAgent string `json:"userAgent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, apperr.Validation("invalid json"))
		return
	}
	sub, err := h.deps.Notifications.RegisterWebPush(r.Context(), notifications.WebPushSubscription{
		TenantID:  p.TenantID,
		UserID:    p.UserID,
		Endpoint:  strings.TrimSpace(body.Endpoint),
		P256dh:    strings.TrimSpace(body.Keys.P256dh),
		Auth:      strings.TrimSpace(body.Keys.Auth),
		UserAgent: strings.TrimSpace(body.UserAgent),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sub)
}

func (h *Handler) unregisterWebPush(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(""))
		return
	}
	if h.deps.Notifications == nil {
		httpx.WriteError(w, apperr.Internal("notifications unavailable", nil))
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := h.deps.Notifications.UnregisterWebPush(r.Context(), p.TenantID, p.UserID, strings.TrimSpace(body.Endpoint)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if tid, err := tenant(r); err == nil {
		h.recordAudit(r, tid, "auth.logout", principalUserID(r))
	}
	token := strings.TrimSpace(r.Header.Get("X-Api-Key"))
	if token == "" {
		token = bearer(r.Header.Get("Authorization"))
	}
	if h.deps.AuthSvc != nil {
		_ = h.deps.AuthSvc.Logout(r.Context(), token)
	}
	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) overviewStats(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Analytics == nil {
		httpx.WriteJSON(w, http.StatusOK, analytics.OverviewStats{})
		return
	}
	st, err := h.deps.Analytics.Overview(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) overviewStatusDistribution(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Analytics == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Analytics.StatusDistribution(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) overviewDistanceTrend(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to := parseRange(r)
	if h.deps.Analytics == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"points": []float64{}})
		return
	}
	points, err := h.deps.Analytics.DistanceTrend(r.Context(), tid, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"points": points})
}

func (h *Handler) overviewActiveTrips(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Analytics == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Analytics.ActiveTrips(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) overviewRecentAlerts(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAnalytics) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	limit := 10
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
			if limit > 50 {
				limit = 50
			}
		}
	}
	if h.deps.Analytics == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Analytics.RecentAlerts(r.Context(), tid, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.enrichAlertAttribution(r, tid, items)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func parseRange(r *http.Request) (time.Time, time.Time) {
	q := r.URL.Query()
	var from, to time.Time
	if v := q.Get("from"); v != "" {
		from, _ = time.Parse(time.RFC3339, v)
	}
	if v := q.Get("to"); v != "" {
		to, _ = time.Parse(time.RFC3339, v)
	}
	return from, to
}

func (h *Handler) listPositions(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Positions == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Positions.ListLatest(r.Context(), tid, 1000)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.enrichPositionAttribution(r, tid, items)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listFleets(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Fleets.List(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createFleet(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Name   string `json:"name"`
		Region string `json:"region"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := h.deps.Fleets.Create(r.Context(), tid, fleets.CreateInput{Name: body.Name, Region: body.Region})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "fleet.create", f.ID)
	httpx.WriteJSON(w, http.StatusCreated, f)
}

func (h *Handler) getFleet(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := h.deps.Fleets.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, f)
}

func (h *Handler) listVehicles(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := h.vehicleListFilter(r)
	if f.IncludeDeleted && !h.wantIncludeDeleted(w, r) {
		return
	}
	res, err := h.deps.Vehicles.ListFiltered(r.Context(), tid, httpx.PageParams(r), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.enrichVehicles(r, tid, res.Items)
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createVehicle(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.ensureQuota(w, r, tid, billing.QuotaVehicles) {
		return
	}
	var body struct {
		FleetID  string `json:"fleetId"`
		BranchID string `json:"branchId"`
		Plate    string `json:"plate"`
		Model    string `json:"model"`
		VIN      string `json:"vin"`
		ClassID  string `json:"classId"`
		GroupID  string `json:"groupId"`
		DeviceID string `json:"deviceId"`
		FuelType string `json:"fuelType"`
		Year     int    `json:"year"`
		Color    string `json:"color"`
		Notes    string `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.deps.Vehicles.Create(r.Context(), tid, vehicles.CreateInput{
		FleetID: body.FleetID, BranchID: body.BranchID, Plate: body.Plate, Model: body.Model,
		VIN: body.VIN, ClassID: body.ClassID, GroupID: body.GroupID, DeviceID: body.DeviceID,
		FuelType: body.FuelType, Year: body.Year, Color: body.Color, Notes: body.Notes,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "vehicle.create", v.ID)
	httpx.WriteJSON(w, http.StatusCreated, v)
}

func (h *Handler) getVehicle(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.deps.Vehicles.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := []vehicles.Vehicle{v}
	h.enrichVehicles(r, tid, items)
	httpx.WriteJSON(w, http.StatusOK, items[0])
}

func (h *Handler) getVehicleServiceHistory(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := h.deps.Vehicles.Get(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	res, err := svc.ListVehicleServiceHistory(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) enrichVehicles(r *http.Request, tid string, items []vehicles.Vehicle) {
	if len(items) == 0 {
		return
	}
	now := time.Now().UTC()
	if h.deps.VehicleStates == nil {
		return
	}
	states, err := h.deps.VehicleStates.ListByTenant(r.Context(), tid)
	if err != nil {
		return
	}
	byID := make(map[string]vehicles.CurrentState, len(states))
	for _, st := range states {
		byID[st.VehicleID] = st
	}
	for i := range items {
		st, ok := byID[items[i].ID]
		if !ok {
			continue
		}
		items[i].Status = vehicles.EffectiveStatusAt(st, now)
		city, odo, fuel := telemetry.EnrichFromAttributes(st.Attributes)
		items[i].City = city
		items[i].Odo = odo
		items[i].Fuel = fuel
	}
}

func (h *Handler) updateVehicle(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		FleetID              string          `json:"fleetId"`
		BranchID             *string         `json:"branchId"`
		Plate                string          `json:"plate"`
		Model                string          `json:"model"`
		VIN                  string          `json:"vin"`
		ClassID              string          `json:"classId"`
		GroupID              string          `json:"groupId"`
		Status               vehicles.Status `json:"status"`
		DeviceID             string          `json:"deviceId"`
		FuelType             string          `json:"fuelType"`
		Year                 *int            `json:"year"`
		Color                string          `json:"color"`
		Notes                string          `json:"notes"`
		SchoolPositionSource *string         `json:"schoolPositionSource"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.deps.Vehicles.Update(r.Context(), tid, r.PathValue("id"), vehicles.UpdateInput{
		FleetID: body.FleetID, BranchID: body.BranchID, Plate: body.Plate, Model: body.Model, VIN: body.VIN,
		ClassID: body.ClassID, GroupID: body.GroupID, Status: body.Status, DeviceID: body.DeviceID,
		FuelType: body.FuelType, Year: body.Year, Color: body.Color, Notes: body.Notes,
		SchoolPositionSource: body.SchoolPositionSource,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "vehicle.update", v.ID)
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) assignVehicleDriver(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		DriverID string `json:"driverId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.deps.Vehicles.AssignDriver(r.Context(), tid, r.PathValue("id"), body.DriverID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "vehicle.assign_driver", v.ID)
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) listDevices(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Devices.List(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDevice(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.ensureQuota(w, r, tid, billing.QuotaDevices) {
		return
	}
	var body struct {
		IMEI   string `json:"imei"`
		Serial string `json:"serial"`
		Model  string `json:"model"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.deps.Devices.Provision(r.Context(), tid, body.IMEI, body.Serial, body.Model)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "device.create", d.ID)
	httpx.WriteJSON(w, http.StatusCreated, d)
}

func (h *Handler) getDevice(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.deps.Devices.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) configureDevice(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body map[string]any
	_ = httpx.DecodeJSON(r, &body)
	d, err := h.deps.Devices.Configure(r.Context(), tid, r.PathValue("id"), body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "device.configure", d.ID)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"accepted": true, "device": d})
}

func (h *Handler) rebootDevice(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.deps.Devices.Reboot(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "device.reboot", d.ID)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"accepted": true, "device": d})
}

func (h *Handler) unassignDevice(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = httpx.DecodeJSON(r, &body)
	d, err := h.deps.Devices.Unassign(r.Context(), tid, r.PathValue("id"), principalUserID(r), body.Reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "device.unassign", d.ID)
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) assignDevice(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		VehicleID string `json:"vehicleId"`
		Reason    string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.deps.Devices.Assign(r.Context(), tid, r.PathValue("id"), body.VehicleID, principalUserID(r), body.Reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "device.assign", d.ID)
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) listDeviceAssignments(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Devices.ListAssignments(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []devices.Assignment{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listAlerts(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	status := alerts.Status(strings.TrimSpace(r.URL.Query().Get("status")))
	switch status {
	case "", alerts.StatusActive, alerts.StatusAcknowledged, alerts.StatusResolved:
	default:
		httpx.WriteError(w, apperr.Validation("status must be active, acknowledged, or resolved"))
		return
	}
	res, err := h.deps.Alerts.List(r.Context(), tid, httpx.PageParams(r), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.enrichAlertAttribution(r, tid, res.Items)
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) getAlert(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.deps.Alerts.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.enrichOneAlertAttribution(r, tid, &a)
	httpx.WriteJSON(w, http.StatusOK, a)
}

func (h *Handler) ackAlert(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	a, err := h.deps.Alerts.Acknowledge(r.Context(), tid, r.PathValue("id"), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "alert.acknowledge", a.ID)
	httpx.WriteJSON(w, http.StatusOK, a)
}

func (h *Handler) resolveAlert(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	a, err := h.deps.Alerts.Resolve(r.Context(), tid, r.PathValue("id"), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "alert.resolve", a.ID)
	httpx.WriteJSON(w, http.StatusOK, a)
}

func (h *Handler) assignAlert(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		AssigneeUserID string `json:"assigneeUserId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.deps.Alerts.Assign(r.Context(), tid, r.PathValue("id"), body.AssigneeUserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a)
}

func (h *Handler) patchAlertNotes(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Notes string `json:"notes"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.deps.Alerts.SetNotes(r.Context(), tid, r.PathValue("id"), body.Notes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "alert.notes", a.ID)
	httpx.WriteJSON(w, http.StatusOK, a)
}

func (h *Handler) bulkAcknowledgeAlerts(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	updated := 0
	for _, id := range body.IDs {
		if _, err := h.deps.Alerts.Acknowledge(r.Context(), tid, id, p.UserID); err == nil {
			updated++
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

func (h *Handler) bulkResolveAlerts(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, _ := auth.FromContext(r.Context())
	updated := 0
	for _, id := range body.IDs {
		if _, err := h.deps.Alerts.Resolve(r.Context(), tid, id, p.UserID); err == nil {
			updated++
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

func (h *Handler) listTrips(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Trips == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.Trips.List(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.TripPlay != nil {
		for i := range items {
			h.deps.TripPlay.EnrichLight(r.Context(), tid, &items[i])
		}
	}
	h.enrichTripAttribution(r, tid, items)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getTrip(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.deps.Trips.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.TripPlay != nil {
		h.deps.TripPlay.Enrich(r.Context(), tid, &t)
	}
	h.enrichOneTripAttribution(r, tid, &t)
	httpx.WriteJSON(w, http.StatusOK, t)
}

func (h *Handler) listTripEvents(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.deps.Trips.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.TripPlay == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	items, err := h.deps.TripPlay.Events(r.Context(), tid, t)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getTripSeries(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.deps.Trips.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.TripPlay == nil {
		httpx.WriteJSON(w, http.StatusOK, trips.Series{Speed: []float64{}, Fuel: []float64{}})
		return
	}
	series, err := h.deps.TripPlay.Series(r.Context(), tid, t)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, series)
}

func (h *Handler) listGeofences(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.deps.Geofences.List(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createGeofence(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Name      string            `json:"name"`
		Shape     geofences.Shape   `json:"shape"`
		CenterLat *float64          `json:"centerLat"`
		CenterLng *float64          `json:"centerLng"`
		RadiusM   *float64          `json:"radiusM"`
		Ring      []geofences.Point `json:"ring"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.deps.Geofences.Create(r.Context(), tid, geofences.CreateInput{
		Name: body.Name, Shape: body.Shape, CenterLat: body.CenterLat, CenterLng: body.CenterLng,
		RadiusM: body.RadiusM, Ring: body.Ring,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "geofence.create", g.ID)
	httpx.WriteJSON(w, http.StatusCreated, g)
}

func (h *Handler) getGeofence(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.deps.Geofences.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, g)
}

func (h *Handler) setGeofenceActive(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Active bool `json:"active"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.deps.Geofences.SetActive(r.Context(), tid, r.PathValue("id"), body.Active)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "geofence.set_active", g.ID)
	httpx.WriteJSON(w, http.StatusOK, g)
}

func (h *Handler) updateGeofence(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body struct {
		Name      string            `json:"name"`
		Shape     geofences.Shape   `json:"shape"`
		CenterLat *float64          `json:"centerLat"`
		CenterLng *float64          `json:"centerLng"`
		RadiusM   *float64          `json:"radiusM"`
		Ring      []geofences.Point `json:"ring"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.deps.Geofences.Update(r.Context(), tid, r.PathValue("id"), geofences.CreateInput{
		Name: body.Name, Shape: body.Shape, CenterLat: body.CenterLat, CenterLng: body.CenterLng,
		RadiusM: body.RadiusM, Ring: body.Ring,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "geofence.update", g.ID)
	httpx.WriteJSON(w, http.StatusOK, g)
}

func (h *Handler) deleteGeofence(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.deps.Geofences.Delete(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "geofence.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

// createExport queues an async export job; a background worker renders the file.
func (h *Handler) createExport(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementExports) {
		return
	}
	if !h.requireCapability(w, r, roles.PermExportsCreate) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Exports == nil {
		httpx.WriteError(w, apperr.Unavailable("exports unavailable"))
		return
	}
	var body struct {
		Resource string         `json:"resource"`
		Type     string         `json:"type"` // web client alias
		Format   string         `json:"format"`
		Filters  map[string]any `json:"filters"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	resource := body.Resource
	if resource == "" {
		resource = body.Type
	}
	if resource == "" {
		resource = "overview"
	}
	if body.Format == "" {
		body.Format = "csv"
	}
	filters := []byte("{}")
	if body.Filters != nil {
		if b, err := jsonMarshal(body.Filters); err == nil {
			filters = b
		}
	}
	job, err := h.deps.Exports.Create(r.Context(), exports.Job{
		TenantID: tid,
		Resource: resource,
		Format:   body.Format,
		Filters:  filters,
		Status:   "queued",
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, job)
}

func (h *Handler) getExport(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementExports) {
		return
	}
	if !h.requireExportDownload(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Exports == nil {
		httpx.WriteError(w, apperr.Unavailable("exports unavailable"))
		return
	}
	job, err := h.deps.Exports.Get(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

func (h *Handler) downloadExport(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementExports) {
		return
	}
	if !h.requireExportDownload(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Exports == nil {
		httpx.WriteError(w, apperr.Unavailable("exports unavailable"))
		return
	}
	name, content, err := h.deps.Exports.GetContent(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if name == "" {
		name = "export.bin"
	}
	ctype := "application/octet-stream"
	if strings.HasSuffix(name, ".csv") {
		ctype = "text/csv"
	} else if strings.HasSuffix(name, ".json") {
		ctype = "application/json"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}
