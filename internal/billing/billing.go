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
	EntitlementSSO       = "sso"
	EntitlementOTA       = "ota"
	EntitlementGDPR      = "gdpr"
)

// Subscription describes a tenant commercial plan.
type Subscription struct {
	TenantID     string   `json:"tenantId"`
	Plan         string   `json:"plan"`
	Status       string   `json:"status"`
	Entitlements []string `json:"entitlements"`
}

// Service is the billing application boundary.
type Service interface {
	GetSubscription(ctx context.Context, tenantID string) (Subscription, error)
	Require(ctx context.Context, tenantID, entitlement string) error
}

// PlanEntitlements returns the entitlement set for a plan name.
func PlanEntitlements(plan string) []string {
	switch NormalizePlan(plan) {
	case "starter":
		return []string{EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch}
	case "professional":
		return []string{
			EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch,
			EntitlementExports, EntitlementAPIKeys, EntitlementAnalytics,
		}
	case "enterprise":
		return []string{
			EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch,
			EntitlementExports, EntitlementAPIKeys, EntitlementAnalytics,
			EntitlementSSO, EntitlementOTA, EntitlementGDPR,
		}
	default:
		// Unknown plans get starter capabilities only.
		return []string{EntitlementFleet, EntitlementAlerts, EntitlementTrips, EntitlementDispatch}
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
