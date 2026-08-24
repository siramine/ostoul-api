package platformcontrol

import "testing"
import "time"

func TestEvaluateTenantHealth_healthy(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	last := now.Add(-time.Hour)
	h := EvaluateTenantHealth(HealthInputs{
		SubscriptionStatus: "active",
		Online:             30,
		Stale:              2,
		Offline:            0,
		DeviceCount:        32,
		LastMessageAt:      &last,
		PendingDLQ:         0,
		QuotaVehicles:      0.4,
		QuotaDevices:       0.3,
		QuotaSeats:         0.2,
		Now:                now,
	})
	if h.Status != HealthHealthy {
		t.Fatalf("status=%s want healthy", h.Status)
	}
}

func TestEvaluateTenantHealth_criticalWins(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	last := now.Add(-time.Hour)
	h := EvaluateTenantHealth(HealthInputs{
		SubscriptionStatus: "suspended",
		Online:             0,
		Stale:              0,
		Offline:            10,
		DeviceCount:        10,
		LastMessageAt:      &last,
		PendingDLQ:         0,
		Now:                now,
	})
	if h.Status != HealthCritical {
		t.Fatalf("status=%s want critical", h.Status)
	}
}

func TestEvaluateTenantHealth_degradedConnectivity(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	last := now.Add(-time.Hour)
	h := EvaluateTenantHealth(HealthInputs{
		SubscriptionStatus: "active",
		Online:             20,
		Stale:              10,
		Offline:            10,
		DeviceCount:        40,
		LastMessageAt:      &last,
		PendingDLQ:         0,
		QuotaVehicles:      0.4,
		Now:                now,
	})
	if h.Status != HealthDegraded {
		t.Fatalf("status=%s want degraded", h.Status)
	}
}

func TestQuotaRatio(t *testing.T) {
	if QuotaRatio(42, 100) != 0.42 {
		t.Fatalf("got %v", QuotaRatio(42, 100))
	}
	if QuotaRatio(5, 0) != 0 {
		t.Fatal("unlimited should be 0")
	}
}
