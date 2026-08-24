package billing_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
)

func TestPlanEntitlements(t *testing.T) {
	if billing.HasEntitlement("Starter", billing.EntitlementSSO) {
		t.Fatal("starter must not include sso")
	}
	if !billing.HasEntitlement("Enterprise", billing.EntitlementSSO) {
		t.Fatal("enterprise must include sso")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementExports) {
		t.Fatal("professional must include exports")
	}
	if billing.HasEntitlement("professional", billing.EntitlementOTA) {
		t.Fatal("professional must not include ota")
	}
	if billing.HasEntitlement("starter", billing.EntitlementReliability) {
		t.Fatal("starter must not include reliability")
	}
	if !billing.HasEntitlement("starter", billing.EntitlementOnboarding) {
		t.Fatal("starter must include onboarding")
	}
	if billing.HasEntitlement("starter", billing.EntitlementTrackingLinks) {
		t.Fatal("starter must not include tracking_links")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementReliability) {
		t.Fatal("professional must include reliability")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementTrackingLinks) {
		t.Fatal("professional must include tracking_links")
	}
	if billing.HasEntitlement("starter", billing.EntitlementScheduledReports) {
		t.Fatal("starter must not include scheduled_reports")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementScheduledReports) {
		t.Fatal("professional must include scheduled_reports")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementScheduledReports) {
		t.Fatal("enterprise must include scheduled_reports")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementReliability) {
		t.Fatal("enterprise must include reliability")
	}
	if billing.HasEntitlement("starter", billing.EntitlementInstallWorkflow) {
		t.Fatal("starter must not include install_workflow")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementInstallWorkflow) {
		t.Fatal("professional must include install_workflow")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementInstallWorkflow) {
		t.Fatal("enterprise must include install_workflow")
	}
	if billing.HasEntitlement("starter", billing.EntitlementHardwareStock) {
		t.Fatal("starter must not include hardware_stock")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementHardwareStock) {
		t.Fatal("professional must include hardware_stock")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementWarranty) {
		t.Fatal("professional must include warranty")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementSupport) {
		t.Fatal("professional must include support")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementSupport) {
		t.Fatal("enterprise must include support")
	}
	if billing.HasEntitlement("professional", billing.EntitlementBranches) {
		t.Fatal("professional must not include branches")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementBranches) {
		t.Fatal("enterprise must include branches")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementCustomRoles) {
		t.Fatal("enterprise must include custom_roles")
	}
	if billing.HasEntitlement("starter", billing.EntitlementMaintenanceDepth) {
		t.Fatal("starter must not include maintenance_depth")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementMaintenanceDepth) {
		t.Fatal("professional must include maintenance_depth")
	}
	if billing.HasEntitlement("starter", billing.EntitlementHardwareCatalog) {
		t.Fatal("starter must not include hardware_catalog")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementHardwareCatalog) {
		t.Fatal("professional must include hardware_catalog")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementHardwareCatalog) {
		t.Fatal("enterprise must include hardware_catalog")
	}
	if billing.HasEntitlement("starter", billing.EntitlementOrgBranding) {
		t.Fatal("starter must not include org_branding")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementOrgBranding) {
		t.Fatal("professional must include org_branding")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementSavedViews) {
		t.Fatal("professional must include saved_views")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementSavedViews) {
		t.Fatal("enterprise must include saved_views")
	}
	if billing.HasEntitlement("professional", billing.EntitlementDataGovernance) {
		t.Fatal("professional must not include data_governance")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementDataGovernance) {
		t.Fatal("enterprise must include data_governance")
	}
	if billing.HasEntitlement("starter", billing.EntitlementRental) {
		t.Fatal("starter must not include rental")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementRental) {
		t.Fatal("professional must include rental")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementRental) {
		t.Fatal("enterprise must include rental")
	}
	if billing.HasEntitlement("starter", billing.EntitlementSchoolTransport) {
		t.Fatal("starter must not include school_transport")
	}
	if !billing.HasEntitlement("professional", billing.EntitlementSchoolTransport) {
		t.Fatal("professional must include school_transport")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementSchoolTransport) {
		t.Fatal("enterprise must include school_transport")
	}
	if billing.HasEntitlement("professional", billing.EntitlementImmobilize) {
		t.Fatal("professional must not include immobilize")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementImmobilize) {
		t.Fatal("enterprise must include immobilize")
	}
	for _, e := range []string{
		billing.EntitlementColdChain,
		billing.EntitlementConstruction,
		billing.EntitlementWaste,
		billing.EntitlementFieldService,
	} {
		if billing.HasEntitlement("starter", e) {
			t.Fatalf("starter must not include %s", e)
		}
		if !billing.HasEntitlement("professional", e) {
			t.Fatalf("professional must include %s", e)
		}
		if !billing.HasEntitlement("enterprise", e) {
			t.Fatalf("enterprise must include %s", e)
		}
	}
	if billing.HasEntitlement("professional", billing.EntitlementDriverSafety) {
		t.Fatal("professional must not include driver_safety")
	}
	if !billing.HasEntitlement("enterprise", billing.EntitlementDriverSafety) {
		t.Fatal("enterprise must include driver_safety")
	}
	if !billing.HasEntitlement("starter", billing.EntitlementFleet) {
		t.Fatal("starter must include fleet")
	}
	if !billing.HasEntitlement("starter", billing.EntitlementAlerts) {
		t.Fatal("starter must include alerts")
	}
	if !billing.HasEntitlement("starter", billing.EntitlementTrips) {
		t.Fatal("starter must include trips")
	}
	if !billing.HasEntitlement("starter", billing.EntitlementDispatch) {
		t.Fatal("starter must include dispatch")
	}
}

func TestInactiveSubscription(t *testing.T) {
	for _, status := range []string{"past_due", "canceled", "cancelled", "suspended", "expired", "PAST_DUE"} {
		if !billing.InactiveSubscription(status) {
			t.Fatalf("%q should be inactive", status)
		}
	}
	for _, status := range []string{"active", "trialing", ""} {
		if billing.InactiveSubscription(status) {
			t.Fatalf("%q should be active", status)
		}
	}
}

func TestTrialExpiredAndDaysLeft(t *testing.T) {
	now := time.Date(2026, 8, 12, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(36 * time.Hour)
	if !billing.TrialExpired("trialing", &past, now) {
		t.Fatal("past trial should be expired")
	}
	if billing.TrialExpired("trialing", &future, now) {
		t.Fatal("future trial should not be expired")
	}
	if billing.TrialExpired("active", &past, now) {
		t.Fatal("active must not expire via trial helper")
	}
	if got := billing.TrialDaysLeft(future, now); got != 2 {
		t.Fatalf("days left=%d want 2", got)
	}
	if got := billing.TrialDaysLeft(past, now); got != 0 {
		t.Fatalf("ended days left=%d", got)
	}
	sub := billing.Subscription{Status: "trialing"}
	billing.AttachTrialFields(&sub, &future, now)
	if sub.TrialEndsAt == "" || sub.TrialDaysLeft == nil || *sub.TrialDaysLeft != 2 {
		t.Fatalf("attach fields: %+v", sub)
	}
}

func TestNormalizePlan(t *testing.T) {
	if got := billing.NormalizePlan("Enterprise"); got != "enterprise" {
		t.Fatalf("got %q", got)
	}
	if got := billing.NormalizePlan("pro"); got != "professional" {
		t.Fatalf("got %q", got)
	}
}

func TestValidPlan(t *testing.T) {
	if !billing.ValidPlan("Enterprise") {
		t.Fatal("enterprise valid")
	}
	if billing.ValidPlan("gold") {
		t.Fatal("gold invalid")
	}
}

func TestLimitsForPlan(t *testing.T) {
	s := billing.LimitsForPlan("starter")
	if s.MaxVehicles != 25 || s.MaxDevices != 25 || s.MaxSeats != 5 {
		t.Fatalf("starter limits=%+v", s)
	}
	p := billing.LimitsForPlan("pro")
	if p.MaxVehicles != 100 || p.MaxDevices != 100 || p.MaxSeats != 25 {
		t.Fatalf("professional limits=%+v", p)
	}
	e := billing.LimitsForPlan("enterprise")
	if e.MaxVehicles != 0 || e.MaxDevices != 0 || e.MaxSeats != 0 {
		t.Fatalf("enterprise must be unlimited (0), got %+v", e)
	}
}

func TestQuotaExceededMeta(t *testing.T) {
	ae := billing.QuotaExceeded(billing.QuotaVehicles, 25, 25)
	if ae == nil || ae.Meta["reason"] != "quota_exceeded" {
		t.Fatalf("meta=%v", ae)
	}
}

func TestSubscriptionStatusForInvoiceEvent(t *testing.T) {
	st, ok := billing.SubscriptionStatusForInvoiceEvent("invoice.payment_succeeded")
	if !ok || st != "active" {
		t.Fatalf("succeeded: %q %v", st, ok)
	}
	st, ok = billing.SubscriptionStatusForInvoiceEvent("invoice.payment_failed")
	if !ok || st != "past_due" {
		t.Fatalf("failed: %q %v", st, ok)
	}
	if _, ok := billing.SubscriptionStatusForInvoiceEvent("invoice.created"); ok {
		t.Fatal("unknown event should not map")
	}
}

func TestStripeTestMode(t *testing.T) {
	if !billing.StripeTestMode("sk_test_abc") {
		t.Fatal("sk_test_ prefix should be test mode")
	}
	if billing.StripeTestMode("sk_live_abc") {
		t.Fatal("sk_live_ prefix should not be test mode")
	}
	if billing.StripeTestMode("") {
		t.Fatal("empty key should not be test mode")
	}
}
