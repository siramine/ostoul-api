package v1

import (
	"net/http"

	"github.com/ostoul/ostoul-api/internal/billing"
)

// EntitlementPathGate documents a route family that must enforce a billing entitlement (IPC W12).
type EntitlementPathGate struct {
	// Prefix is the /api/v1 path prefix covered by this gate (for docs / coverage).
	Prefix string
	// Entitlement is the billing flag required.
	Entitlement string
	// ProbeMethod defaults to GET when empty.
	ProbeMethod string
	// ProbePath is a concrete path used by denial / coverage tests.
	ProbePath string
}

// EntitlementPathGates is the IPC W12 registry of gated route families.
// Coverage tests hit ProbePath with a billing mock that denies Entitlement.
var EntitlementPathGates = []EntitlementPathGate{
	{Prefix: "/api/v1/fleets", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/fleets"},
	{Prefix: "/api/v1/vehicles", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/vehicles"},
	{Prefix: "/api/v1/devices", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/devices"},
	{Prefix: "/api/v1/vehicles/positions", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/vehicles/positions"},
	{Prefix: "/api/v1/stream/positions", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/stream/positions"},
	{Prefix: "/api/v1/ws/fleet", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/ws/fleet"},
	{Prefix: "/api/v1/map/cities", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/map/cities"},
	{Prefix: "/api/v1/geofences", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/geofences"},
	{Prefix: "/api/v1/assets", Entitlement: billing.EntitlementFleet, ProbePath: "/api/v1/assets"},

	{Prefix: "/api/v1/alerts", Entitlement: billing.EntitlementAlerts, ProbePath: "/api/v1/alerts"},
	{Prefix: "/api/v1/alert-rules", Entitlement: billing.EntitlementAlerts, ProbePath: "/api/v1/alert-rules"},
	{Prefix: "/api/v1/stream/alerts", Entitlement: billing.EntitlementAlerts, ProbePath: "/api/v1/stream/alerts"},

	{Prefix: "/api/v1/trips", Entitlement: billing.EntitlementTrips, ProbePath: "/api/v1/trips"},

	{Prefix: "/api/v1/jobs", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/jobs"},
	{Prefix: "/api/v1/drivers/me/jobs", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/drivers/me/jobs"},
	{Prefix: "/api/v1/ops/exceptions", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/ops/exceptions"},
	{Prefix: "/api/v1/ops/can-assign", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/ops/can-assign"},
	{Prefix: "/api/v1/dispatch/settings", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/dispatch/settings"},
	{Prefix: "/api/v1/dvir", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/dvir/templates"},
	{Prefix: "/api/v1/fuel-logs", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/fuel-logs"},
	{Prefix: "/api/v1/driver-shifts", Entitlement: billing.EntitlementDispatch, ProbePath: "/api/v1/driver-shifts"},

	// Sold add-ons (representative probes; handlers already call requireEntitlement).
	{Prefix: "/api/v1/overview", Entitlement: billing.EntitlementAnalytics, ProbePath: "/api/v1/overview/stats"},
	{Prefix: "/api/v1/analytics/hub", Entitlement: billing.EntitlementAnalytics, ProbePath: "/api/v1/analytics/hub/catalog"},
	{Prefix: "/api/v1/exports", Entitlement: billing.EntitlementExports, ProbePath: "/api/v1/exports/exp_probe"},
	{Prefix: "/api/v1/integrations/hub", Entitlement: billing.EntitlementAPIKeys, ProbePath: "/api/v1/integrations/hub/summary"},
	{Prefix: "/api/v1/integrations/api-key-templates", Entitlement: billing.EntitlementAPIKeys, ProbePath: "/api/v1/integrations/api-key-templates"},
	{Prefix: "/api/v1/api-keys", Entitlement: billing.EntitlementAPIKeys, ProbePath: "/api/v1/api-keys"},
	{Prefix: "/api/v1/sso/connections", Entitlement: billing.EntitlementSSO, ProbePath: "/api/v1/sso/connections"},
	{Prefix: "/api/v1/ota/campaigns", Entitlement: billing.EntitlementOTA, ProbePath: "/api/v1/ota/campaigns"},
	{Prefix: "/api/v1/gdpr/requests", Entitlement: billing.EntitlementGDPR, ProbePath: "/api/v1/gdpr/requests"},
	{Prefix: "/api/v1/reliability", Entitlement: billing.EntitlementReliability, ProbePath: "/api/v1/reliability/summary"},
	{Prefix: "/api/v1/report-schedules", Entitlement: billing.EntitlementScheduledReports, ProbePath: "/api/v1/report-schedules"},
	{Prefix: "/api/v1/fuel/analytics", Entitlement: billing.EntitlementFuelAnalytics, ProbePath: "/api/v1/fuel/analytics/summary"},
	{Prefix: "/api/v1/fuel/probe", Entitlement: billing.EntitlementFuelAnalytics, ProbePath: "/api/v1/fuel/probe/series?vehicleId=veh_probe"},
	{Prefix: "/api/v1/fuel/reconciliation", Entitlement: billing.EntitlementFuelAnalytics, ProbePath: "/api/v1/fuel/reconciliation/transactions"},
	{Prefix: "/api/v1/fuel/fraud", Entitlement: billing.EntitlementFuelAnalytics, ProbePath: "/api/v1/fuel/fraud/exceptions"},
	{Prefix: "/api/v1/onboarding", Entitlement: billing.EntitlementOnboarding, ProbePath: "/api/v1/onboarding"},
	{Prefix: "/api/v1/installations", Entitlement: billing.EntitlementInstallWorkflow, ProbePath: "/api/v1/installations"},
	{Prefix: "/api/v1/hardware-stock", Entitlement: billing.EntitlementHardwareStock, ProbePath: "/api/v1/hardware-stock/items"},
	{Prefix: "/api/v1/hardware-lifecycle", Entitlement: billing.EntitlementHardwareStock, ProbePath: "/api/v1/hardware-lifecycle/summary"},
	{Prefix: "/api/v1/warranties", Entitlement: billing.EntitlementWarranty, ProbePath: "/api/v1/warranties"},
	{Prefix: "/api/v1/support/tickets", Entitlement: billing.EntitlementSupport, ProbePath: "/api/v1/support/tickets"},
	{Prefix: "/api/v1/branches", Entitlement: billing.EntitlementBranches, ProbePath: "/api/v1/branches"},
	{Prefix: "/api/v1/roles", Entitlement: billing.EntitlementCustomRoles, ProbePath: "/api/v1/roles"},
	{Prefix: "/api/v1/governance", Entitlement: billing.EntitlementCustomRoles, ProbePath: "/api/v1/governance/trust-summary"},
	{Prefix: "/api/v1/maintenance/vendors", Entitlement: billing.EntitlementMaintenanceDepth, ProbePath: "/api/v1/maintenance/vendors"},
	{Prefix: "/api/v1/maintenance/pm-due", Entitlement: billing.EntitlementMaintenanceDepth, ProbePath: "/api/v1/maintenance/pm-due"},
	{Prefix: "/api/v1/maintenance/fault-triage", Entitlement: billing.EntitlementMaintenanceDepth, ProbePath: "/api/v1/maintenance/fault-triage"},
	{Prefix: "/api/v1/drivers/reminder-settings", Entitlement: billing.EntitlementDriverCompliance, ProbePath: "/api/v1/drivers/reminder-settings"},
	{Prefix: "/api/v1/compliance/workspace", Entitlement: billing.EntitlementDriverCompliance, ProbePath: "/api/v1/compliance/workspace/summary"},
	{Prefix: "/api/v1/dispatch/templates", Entitlement: billing.EntitlementDispatchOps, ProbePath: "/api/v1/dispatch/templates"},
	{Prefix: "/api/v1/saved-views", Entitlement: billing.EntitlementSavedViews, ProbePath: "/api/v1/saved-views"},
	{Prefix: "/api/v1/retention-settings", Entitlement: billing.EntitlementDataGovernance, ProbePath: "/api/v1/retention-settings"},
	{Prefix: "/api/v1/rental/customers", Entitlement: billing.EntitlementRental, ProbePath: "/api/v1/rental/customers"},
	{Prefix: "/api/v1/school/students", Entitlement: billing.EntitlementSchoolTransport, ProbePath: "/api/v1/school/students"},
	{Prefix: "/api/v1/immobilize/requests", Entitlement: billing.EntitlementImmobilize, ProbePath: "/api/v1/immobilize/requests"},
	{Prefix: "/api/v1/cold-chain", Entitlement: billing.EntitlementColdChain, ProbePath: "/api/v1/cold-chain/live?vehicleId=veh_probe"},
	{Prefix: "/api/v1/construction", Entitlement: billing.EntitlementConstruction, ProbePath: "/api/v1/construction/hours"},
	{Prefix: "/api/v1/field-service", Entitlement: billing.EntitlementFieldService, ProbePath: "/api/v1/field-service/presets"},
	{Prefix: "/api/v1/portal", Entitlement: billing.EntitlementTrackingLinks, ProbePath: "/api/v1/portal/settings"},
	{Prefix: "/api/v1/tracking-links/analytics", Entitlement: billing.EntitlementTrackingLinks, ProbePath: "/api/v1/tracking-links/analytics"},
	{Prefix: "/api/v1/waste", Entitlement: billing.EntitlementWaste, ProbePath: "/api/v1/waste/contracts"},
	{Prefix: "/api/v1/drivers/{id}/safety", Entitlement: billing.EntitlementDriverSafety, ProbePath: "/api/v1/drivers/drv_probe/safety"},
	{Prefix: "/api/v1/safety", Entitlement: billing.EntitlementDriverSafety, ProbePath: "/api/v1/safety/summary"},
	{Prefix: "/api/v1/coaching", Entitlement: billing.EntitlementDriverSafety, ProbePath: "/api/v1/coaching"},
}

// entitled runs requireEntitlement then next (used inside withAuth / withWrite wrappers).
func (h *Handler) entitled(flag string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.requireEntitlement(w, r, flag) {
			return
		}
		next(w, r)
	}
}

func (h *Handler) withAuthEnt(flag string, next http.HandlerFunc) http.Handler {
	return h.withAuth(h.entitled(flag, next))
}

func (h *Handler) withWriteEnt(flag string, next http.HandlerFunc) http.Handler {
	return h.withWrite(h.entitled(flag, next))
}

func (h *Handler) withAdminEnt(flag string, next http.HandlerFunc) http.Handler {
	return h.withAdmin(h.entitled(flag, next))
}

func (h *Handler) withDriverWriteEnt(flag string, next http.HandlerFunc) http.Handler {
	return h.withDriverWrite(h.entitled(flag, next))
}
