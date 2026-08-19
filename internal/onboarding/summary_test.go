package onboarding

import (
	"testing"
	"time"
)

func TestSummaryFromState(t *testing.T) {
	now := time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)
	st := State{
		Definitions: DefaultSteps(),
		Steps: map[string]StepState{
			"org_profile":      {Status: StepComplete},
			"add_vehicles":     {Status: StepComplete},
			"add_drivers":      {Status: StepDismissed},
			"register_devices": {Status: StepPending},
			"assign_devices":   {Status: StepBlocked},
		},
		UpdatedAt: now,
	}
	sum := SummaryFromState(st)
	if sum.Completed != 2 {
		t.Fatalf("completed=%d want 2", sum.Completed)
	}
	if sum.Dismissed != 1 {
		t.Fatalf("dismissed=%d want 1", sum.Dismissed)
	}
	if sum.Blocked != 1 {
		t.Fatalf("blocked=%d want 1", sum.Blocked)
	}
	if sum.Total != len(DefaultSteps()) {
		t.Fatalf("total=%d want %d", sum.Total, len(DefaultSteps()))
	}
	wantPct := (sum.Completed + sum.Dismissed) * 100 / sum.Total
	if sum.PercentComplete != wantPct {
		t.Fatalf("percentComplete=%d want %d", sum.PercentComplete, wantPct)
	}
	if !sum.UpdatedAt.Equal(now) {
		t.Fatalf("updatedAt mismatch")
	}
}
