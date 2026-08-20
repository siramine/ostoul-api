package driversafety

import (
	"testing"
	"time"
)

func TestComputeCoachingSLAAcknowledgeBreach(t *testing.T) {
	created := time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)
	now := created.Add(25 * time.Hour)
	sla := ComputeCoachingSLA(StatusOpen, created.Format(time.RFC3339), now)
	if sla.State != SLAStateBreached || sla.Phase != SLAPhaseAcknowledge {
		t.Fatalf("sla=%+v want breached/acknowledge", sla)
	}
}

func TestComputeCoachingSLACompleteDueSoon(t *testing.T) {
	created := time.Date(2026, 8, 13, 10, 0, 0, 0, time.UTC)
	now := created.Add(time.Duration(CompleteSLAHours)*time.Hour - 12*time.Hour)
	sla := ComputeCoachingSLA(StatusAcknowledged, created.Format(time.RFC3339), now)
	if sla.State != SLAStateDueSoon || sla.Phase != SLAPhaseComplete {
		t.Fatalf("sla=%+v want due_soon/complete", sla)
	}
}

func TestComputeCoachingSLAClosed(t *testing.T) {
	created := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	now := created.Add(30 * 24 * time.Hour)
	sla := ComputeCoachingSLA(StatusDone, created.Format(time.RFC3339), now)
	if sla.State != SLAStateNone || sla.Phase != SLAPhaseClosed {
		t.Fatalf("sla=%+v want none/closed", sla)
	}
}

func TestExplainScoreMatchesCompute(t *testing.T) {
	exp := ExplainScore(2, 1, 0)
	if exp.Score == nil || *exp.Score != 76 {
		t.Fatalf("score=%v want 76", exp.Score)
	}
	if exp.TotalDeduction != 24 {
		t.Fatalf("deduction=%d", exp.TotalDeduction)
	}
	if exp.Formula != FormulaID {
		t.Fatalf("formula=%q", exp.Formula)
	}
	if len(exp.Lines) != 3 {
		t.Fatalf("lines=%d", len(exp.Lines))
	}
}
