package reports

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
)

func TestBuildCatalogEntitlements(t *testing.T) {
	ent := map[string]bool{
		billing.EntitlementAnalytics:        true,
		billing.EntitlementScheduledReports: false,
		billing.EntitlementRental:           true,
	}
	cat := BuildCatalog(func(flag string) bool { return ent[flag] })
	if len(cat.Templates) != len(hubTemplateDefs) {
		t.Fatalf("expected %d templates, got %d", len(hubTemplateDefs), len(cat.Templates))
	}
	var exec, maintCosts, rental *HubTemplate
	for i := range cat.Templates {
		switch cat.Templates[i].ID {
		case TemplateExecutive:
			exec = &cat.Templates[i]
		case "maintenance_costs":
			maintCosts = &cat.Templates[i]
		case "rental_utilization":
			rental = &cat.Templates[i]
		}
	}
	if exec == nil || exec.Entitled {
		t.Fatalf("executive template entitled=%v, want false", exec != nil && exec.Entitled)
	}
	if maintCosts == nil || !maintCosts.Entitled {
		t.Fatalf("maintenance costs entitled=%v, want true", maintCosts != nil && maintCosts.Entitled)
	}
	if rental == nil || !rental.Entitled {
		t.Fatalf("rental template entitled=%v, want true", rental != nil && rental.Entitled)
	}
}

func TestSummaryFromSnapshotTotals(t *testing.T) {
	from := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(30 * 24 * time.Hour)
	snap := Snapshot{
		PeriodStart: from, PeriodEnd: to,
		DistanceKm: 1200, FuelLiters: 500, FuelCostMAD: 7500,
		FuelAnomalies: 3, IdleLiters: 20, IdleCostMAD: 300, IdleHours: 10,
	}
	maint := &HubMaintenanceSummary{PartsMad: 1000, LabourMad: 500, TotalMad: 1500, WorkOrderCount: 2}
	sum := SummaryFromSnapshot(snap, "MAD", HubSummaryOpts{IncludeFuelAnomalies: true, IncludeMaintenance: true}, maint)
	if sum.Source != HubSummarySourceExecutive {
		t.Fatalf("source=%q", sum.Source)
	}
	if sum.Fuel.Anomalies != 3 {
		t.Fatalf("anomalies=%d", sum.Fuel.Anomalies)
	}
	if sum.TotalCostMad != 9000 {
		t.Fatalf("totalCostMad=%v want 9000", sum.TotalCostMad)
	}
	if sum.Maintenance == nil || sum.Maintenance.TotalMad != 1500 {
		t.Fatal("expected maintenance section")
	}
}
