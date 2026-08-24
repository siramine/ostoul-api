package billing

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Entitlement flags checked at request time.
const (
	EntitlementFleet     = "fleet"
	EntitlementAlerts    = "alerts"
	EntitlementTrips     = "trips"
	EntitlementExports   = "exports"
	EntitlementAPIKeys   = "api_keys"
	EntitlementAnalytics = "analytics"
	EntitlementDispatch  = "dispatch"
	EntitlementSSO         = "sso"
	EntitlementOTA         = "ota"
	EntitlementGDPR        = "gdpr"
	EntitlementReliability = "reliability"
	EntitlementTrackingLinks = "tracking_links"
	EntitlementScheduledReports = "scheduled_reports"
	EntitlementFuelAnalytics = "fuel_analytics"
	EntitlementOnboarding = "onboarding"
	EntitlementInstallWorkflow = "install_workflow"
	EntitlementHardwareStock = "hardware_stock"
	EntitlementWarranty      = "warranty"
	EntitlementSupport       = "support"
	EntitlementBranches         = "branches"
	EntitlementCustomRoles      = "custom_roles"
	EntitlementMaintenanceDepth = "maintenance_depth"
	EntitlementDriverCompliance = "driver_compliance"
	EntitlementDispatchOps      = "dispatch_ops"
	EntitlementHardwareCatalog  = "hardware_catalog"
	EntitlementOrgBranding      = "org_branding"
	EntitlementSavedViews       = "saved_views"
	EntitlementDataGovernance   = "data_governance"
	EntitlementRental           = "rental"
	EntitlementSchoolTransport  = "school_transport"
	EntitlementImmobilize       = "immobilize"
	// EntitlementDriverSafety is Enterprise (IPC W4).
	EntitlementDriverSafety = "driver_safety"
	// O13 verticals (Professional+).
	EntitlementColdChain     = "cold_chain"
	EntitlementConstruction  = "construction"
	EntitlementWaste         = "waste"
	EntitlementFieldService  = "field_service"
)

// PlanUsage is current tenant consumption against plan caps (COMP-05a).
type PlanUsage struct {
	Vehicles int `json:"vehicles"`
	Devices  int `json:"devices"`
	Seats    int `json:"seats"`
}

// Subscription describes a tenant commercial plan.
type Subscription struct {
	TenantID           string       `json:"tenantId"`
	Plan               string       `json:"plan"`
	Status             string       `json:"status"`
	Entitlements       []string     `json:"entitlements"`
	Provider           string       `json:"provider,omitempty"`
	ProviderCustomerID string       `json:"providerCustomerId,omitempty"`
	ProviderSubscriptionID string   `json:"providerSubscriptionId,omitempty"`
	StripeTestMode     bool         `json:"stripeTestMode,omitempty"`
	ProviderConfigured bool         `json:"providerConfigured"`
	CurrentPeriodEnd   string       `json:"currentPeriodEnd,omitempty"`
	CancelAtPeriodEnd  bool         `json:"cancelAtPeriodEnd,omitempty"`
	TrialEndsAt        string       `json:"trialEndsAt,omitempty"`
	TrialDaysLeft      *int         `json:"trialDaysLeft,omitempty"`
	CheckoutAvailable  bool         `json:"checkoutAvailable"`
	PortalAvailable    bool         `json:"portalAvailable"`
	Limits             *PlanLimits  `json:"limits,omitempty"`
	Usage              *PlanUsage   `json:"usage,omitempty"`
}

// PlanUpdate is the admin PATCH /billing/plan payload (IPC W10).
type PlanUpdate struct {
	Plan        string
	Status      string     // optional: active | trialing
	TrialEndsAt *time.Time // required when Status=trialing
	// KeepStatus updates plan only (platform plan change without reactivating).
	KeepStatus bool
}

// CheckoutSession is a Stripe Checkout redirect.
type CheckoutSession struct {
	URL string `json:"url"`
}

// PortalSession is a Stripe Customer Portal redirect.
type PortalSession struct {
	URL string `json:"url"`
}

// Resource names for plan quota checks.
const (
	QuotaVehicles = "vehicles"
	QuotaDevices  = "devices"
	QuotaSeats    = "seats"
)

// PlanLimits is the commercial cap set for a plan. Zero means unlimited.
type PlanLimits struct {
	MaxVehicles int `json:"maxVehicles"`
	MaxDevices  int `json:"maxDevices"`
	MaxSeats    int `json:"maxSeats"`
}

// LimitsForPlan returns seat/device/vehicle caps for a plan.
func LimitsForPlan(plan string) PlanLimits {
	switch NormalizePlan(plan) {
	case "starter":
		return PlanLimits{MaxVehicles: 25, MaxDevices: 25, MaxSeats: 5}
	case "professional":
		return PlanLimits{MaxVehicles: 100, MaxDevices: 100, MaxSeats: 25}
	case "enterprise":
		return PlanLimits{MaxVehicles: 0, MaxDevices: 0, MaxSeats: 0}
	default:
		return PlanLimits{MaxVehicles: 25, MaxDevices: 25, MaxSeats: 5}
	}
}

// QuotaExceeded returns a forbidden error when a plan cap is hit.
func QuotaExceeded(resource string, limit, used int) *apperr.Error {
	ae := apperr.Forbidden(resource + " quota exceeded for plan")
	ae.Meta = map[string]string{
		"resource": resource,
		"limit":    strconv.Itoa(limit),
		"used":     strconv.Itoa(used),
		"reason":   "quota_exceeded",
	}
	return ae
}

// Service is the billing application boundary.
type Service interface {
	GetSubscription(ctx context.Context, tenantID string) (Subscription, error)
	Require(ctx context.Context, tenantID, entitlement string) error
	// EnsureQuota rejects create when the tenant is at/over the plan cap for resource
	// (vehicles, devices, or seats). Enterprise (0) is unlimited.
	EnsureQuota(ctx context.Context, tenantID, resource string) error
	CreateCheckoutSession(ctx context.Context, tenantID, plan, successURL, cancelURL string) (CheckoutSession, error)
	CreatePortalSession(ctx context.Context, tenantID, returnURL string) (PortalSession, error)
	HandleStripeWebhook(ctx context.Context, payload []byte, sigHeader string) error
	SetPlan(ctx context.Context, tenantID string, in PlanUpdate) (Subscription, error)
	// SetSubscriptionStatus sets subscriptions.status (platform suspend/reactivate).
	// Allowed: active | suspended.
	SetSubscriptionStatus(ctx context.Context, tenantID, status string) (Subscription, error)
	ProviderConfigured() bool
}

// PlanEntitlements returns the entitlement set for a plan name.
func PlanEntitlements(plan string) []string {
	switch NormalizePlan(plan) {
	case "starter":
		return []string{EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch, EntitlementOnboarding}
	case "professional":
		return []string{
			EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch,
			EntitlementExports, EntitlementAPIKeys, EntitlementAnalytics,
			EntitlementReliability, EntitlementTrackingLinks, EntitlementScheduledReports,
			EntitlementFuelAnalytics, EntitlementOnboarding, EntitlementInstallWorkflow,
			EntitlementHardwareStock, EntitlementWarranty, EntitlementSupport,
			EntitlementMaintenanceDepth, EntitlementDriverCompliance, EntitlementDispatchOps,
			EntitlementHardwareCatalog, EntitlementOrgBranding, EntitlementSavedViews,
			EntitlementRental, EntitlementSchoolTransport,
			EntitlementColdChain, EntitlementConstruction, EntitlementWaste, EntitlementFieldService,
		}
	case "enterprise":
		return []string{
			EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch,
			EntitlementExports, EntitlementAPIKeys, EntitlementAnalytics,
			EntitlementSSO, EntitlementOTA, EntitlementGDPR, EntitlementReliability,
			EntitlementTrackingLinks, EntitlementScheduledReports, EntitlementFuelAnalytics,
			EntitlementOnboarding, EntitlementInstallWorkflow,
			EntitlementHardwareStock, EntitlementWarranty, EntitlementSupport,
			EntitlementMaintenanceDepth, EntitlementDriverCompliance, EntitlementDispatchOps,
			EntitlementHardwareCatalog, EntitlementOrgBranding, EntitlementSavedViews,
			EntitlementBranches, EntitlementCustomRoles, EntitlementDataGovernance,
			EntitlementRental, EntitlementSchoolTransport, EntitlementImmobilize,
			EntitlementDriverSafety,
			EntitlementColdChain, EntitlementConstruction, EntitlementWaste, EntitlementFieldService,
		}
	default:
		// Unknown plans get starter capabilities only.
		return []string{EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch, EntitlementOnboarding}
	}
}

// NormalizePlan lowercases and maps display names onto canonical plan ids.
func NormalizePlan(plan string) string {
	p := strings.ToLower(strings.TrimSpace(plan))
	switch p {
	case "pro":
		return "professional"
	case "":
		return "starter"
	default:
		return p
	}
}

// ValidPlan reports whether plan is a known commercial tier.
func ValidPlan(plan string) bool {
	switch NormalizePlan(plan) {
	case "starter", "professional", "enterprise":
		return true
	default:
		return false
	}
}

// HasEntitlement reports whether plan includes flag.
func HasEntitlement(plan, entitlement string) bool {
	want := strings.ToLower(strings.TrimSpace(entitlement))
	for _, e := range PlanEntitlements(plan) {
		if e == want {
			return true
		}
	}
	return false
}

// InactiveSubscription reports whether status must block core product APIs.
func InactiveSubscription(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "canceled", "cancelled", "suspended", "past_due", "expired":
		return true
	default:
		return false
	}
}

// TrialExpired reports whether a trialing subscription has passed its end time.
func TrialExpired(status string, trialEndsAt *time.Time, now time.Time) bool {
	if !strings.EqualFold(strings.TrimSpace(status), "trialing") {
		return false
	}
	if trialEndsAt == nil {
		return false
	}
	return !trialEndsAt.After(now.UTC())
}

// TrialDaysLeft returns ceiling days remaining until trialEndsAt (0 if ended).
func TrialDaysLeft(trialEndsAt time.Time, now time.Time) int {
	rem := trialEndsAt.UTC().Sub(now.UTC())
	if rem <= 0 {
		return 0
	}
	return int(math.Ceil(rem.Hours() / 24))
}

// AttachTrialFields sets TrialEndsAt / TrialDaysLeft on a subscription snapshot.
func AttachTrialFields(sub *Subscription, trialEndsAt *time.Time, now time.Time) {
	if sub == nil || trialEndsAt == nil {
		return
	}
	sub.TrialEndsAt = trialEndsAt.UTC().Format(time.RFC3339)
	if strings.EqualFold(sub.Status, "trialing") {
		days := TrialDaysLeft(*trialEndsAt, now)
		sub.TrialDaysLeft = &days
	}
}

// SubscriptionInactive returns a forbidden error for unpaid/canceled status.
func SubscriptionInactive(plan, status string) *apperr.Error {
	ae := apperr.Forbidden("subscription " + strings.ToLower(strings.TrimSpace(status)))
	ae.Meta = map[string]string{
		"plan":   NormalizePlan(plan),
		"status": strings.ToLower(strings.TrimSpace(status)),
		"reason": "subscription_inactive",
	}
	return ae
}

// SubscriptionStatusForInvoiceEvent maps Stripe invoice webhooks onto local status.
func SubscriptionStatusForInvoiceEvent(eventType string) (status string, ok bool) {
	switch eventType {
	case "invoice.payment_succeeded":
		return "active", true
	case "invoice.payment_failed":
		return "past_due", true
	default:
		return "", false
	}
}

// StripeTestMode reports whether the Stripe secret key is test mode (sk_test_).
func StripeTestMode(secretKey string) bool {
	return strings.HasPrefix(strings.TrimSpace(secretKey), "sk_test_")
}

// PlanRequired returns a forbidden error with plan meta.
func PlanRequired(plan, entitlement string) *apperr.Error {
	ae := apperr.Forbidden("plan does not include " + entitlement)
	ae.Meta = map[string]string{
		"plan":        NormalizePlan(plan),
		"entitlement": entitlement,
		"reason":      "plan_required",
	}
	return ae
}
