package billing_test

import (
	"testing"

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
}

func TestInactiveSubscription(t *testing.T) {
	for _, status := range []string{"past_due", "canceled", "cancelled", "suspended", "PAST_DUE"} {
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
