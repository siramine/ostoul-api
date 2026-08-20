package maintenance_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/maintenance"
)

func TestRecommendFaultKnown(t *testing.T) {
	t.Parallel()
	risk, cat, action := maintenance.RecommendFault("P0300")
	if risk != maintenance.RiskHigh || cat != maintenance.CategoryEngine {
		t.Fatalf("P0300: risk=%s cat=%s", risk, cat)
	}
	if action.WOPriority != "High" || action.BlocksDispatch {
		t.Fatalf("action=%+v", action)
	}
	risk, _, action = maintenance.RecommendFault("C0035")
	if risk != maintenance.RiskHigh || !action.BlocksDispatch {
		t.Fatalf("C0035 should block dispatch: %+v", action)
	}
}

func TestRecommendFaultPrefix(t *testing.T) {
	t.Parallel()
	risk, cat, _ := maintenance.RecommendFault("P0312")
	if risk != maintenance.RiskHigh || cat != maintenance.CategoryEngine {
		t.Fatalf("misfire family: %s %s", risk, cat)
	}
	risk, _, action := maintenance.RecommendFault("ENGINE_OVERHEAT")
	if risk != maintenance.RiskCritical || !action.BlocksDispatch {
		t.Fatalf("overheat: %s %+v", risk, action)
	}
}

func TestRiskRank(t *testing.T) {
	t.Parallel()
	if maintenance.RiskRank(maintenance.RiskCritical) >= maintenance.RiskRank(maintenance.RiskHigh) {
		t.Fatal("critical should rank before high")
	}
}
