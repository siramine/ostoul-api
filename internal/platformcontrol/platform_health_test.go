package platformcontrol

import (
	"testing"
	"time"
)

func TestBuildDegradedTenantsAndCounts(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	old := now.Add(-48 * time.Hour)
	cands := []TenantHealthCandidate{
		{
			ID: "org_ok", Name: "Healthy Co", Plan: "starter", SubscriptionStatus: "active",
			Online: 10, DeviceCount: 10, VehicleCount: 10, UserCount: 2,
			LastMessageAt: &now,
		},
		{
			ID: "org_deg", Name: "Degraded Co", Plan: "starter", SubscriptionStatus: "past_due",
			Online: 8, Stale: 2, Offline: 0, DeviceCount: 10, VehicleCount: 10, UserCount: 2,
			LastMessageAt: &now,
		},
		{
			ID: "org_crit", Name: "Critical Co", Plan: "starter", SubscriptionStatus: "suspended",
			Online: 0, Offline: 10, DeviceCount: 10, VehicleCount: 10, UserCount: 2,
			LastMessageAt: &old,
			PendingDLQ:    25,
		},
	}

	deg, crit := CountHealthStatuses(cands, now)
	if deg != 1 || crit != 1 {
		t.Fatalf("counts degraded=%d critical=%d", deg, crit)
	}

	rows := BuildDegradedTenants(cands, now)
	if len(rows) != 2 {
		t.Fatalf("expected 2 degraded rows, got %d", len(rows))
	}
	byID := map[string]DegradedTenant{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	if byID["org_deg"].Status != HealthDegraded {
		t.Fatalf("org_deg status %s", byID["org_deg"].Status)
	}
	if byID["org_crit"].Status != HealthCritical {
		t.Fatalf("org_crit status %s", byID["org_crit"].Status)
	}
	if _, ok := byID["org_ok"]; ok {
		t.Fatal("healthy tenant should not appear")
	}
}
