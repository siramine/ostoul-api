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
