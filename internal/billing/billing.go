package billing

import (
	"context"
	"strings"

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
)

// Subscription describes a tenant commercial plan.
type Subscription struct {
	TenantID            string   `json:"tenantId"`
	Plan                string   `json:"plan"`
	Status              string   `json:"status"`
	Entitlements        []string `json:"entitlements"`
	Provider            string   `json:"provider,omitempty"`
	ProviderConfigured  bool     `json:"providerConfigured"`
	CurrentPeriodEnd    string   `json:"currentPeriodEnd,omitempty"`
	CancelAtPeriodEnd   bool     `json:"cancelAtPeriodEnd,omitempty"`
	CheckoutAvailable   bool     `json:"checkoutAvailable"`
	PortalAvailable     bool     `json:"portalAvailable"`
}

// CheckoutSession is a Stripe Checkout redirect.
type CheckoutSession struct {
	URL string `json:"url"`
}

// PortalSession is a Stripe Customer Portal redirect.
type PortalSession struct {
	URL string `json:"url"`
}

// Service is the billing application boundary.
type Service interface {
	GetSubscription(ctx context.Context, tenantID string) (Subscription, error)
	Require(ctx context.Context, tenantID, entitlement string) error
	CreateCheckoutSession(ctx context.Context, tenantID, plan, successURL, cancelURL string) (CheckoutSession, error)
	CreatePortalSession(ctx context.Context, tenantID, returnURL string) (PortalSession, error)
	HandleStripeWebhook(ctx context.Context, payload []byte, sigHeader string) error
	SetPlan(ctx context.Context, tenantID, plan string) (Subscription, error)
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
		}
	case "enterprise":
		return []string{
			EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch,
			EntitlementExports, EntitlementAPIKeys, EntitlementAnalytics,
			EntitlementSSO, EntitlementOTA, EntitlementGDPR, EntitlementReliability,
			EntitlementTrackingLinks, EntitlementScheduledReports, EntitlementFuelAnalytics,
			EntitlementOnboarding, EntitlementInstallWorkflow,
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
	case "canceled", "cancelled", "suspended", "past_due":
		return true
	default:
		return false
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
