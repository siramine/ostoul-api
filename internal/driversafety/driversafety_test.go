package driversafety

import "testing"

func TestComputeScoreExample(t *testing.T) {
	// Feature doc: 2 overspeed, 1 harsh, 0 idle → 76
	score, c := ComputeScore(2, 1, 0)
	if score != 76 {
		t.Fatalf("score=%d want 76", score)
	}
	if c.Overspeed != 2 || c.HarshBraking != 1 || c.IdleTimeout != 0 {
		t.Fatalf("components=%+v", c)
	}
	if c.Deduction != 24 {
		t.Fatalf("deduction=%d want 24", c.Deduction)
	}
}

func TestComputeScoreCaps(t *testing.T) {
	// Caps: 5/5/10 — over-cap does not deepen deduction
	a, _ := ComputeScore(5, 5, 10)
	b, _ := ComputeScore(50, 50, 100)
	if a != b || a != 0 {
		t.Fatalf("capped scores a=%d b=%d want both 0", a, b)
	}
}

func TestComputeScorePerfectDay(t *testing.T) {
	score, c := ComputeScore(0, 0, 0)
	if score != 100 || c.Deduction != 0 {
		t.Fatalf("score=%d components=%+v", score, c)
	}
}

func TestIsScoredAlertType(t *testing.T) {
	if !IsScoredAlertType("overspeed") || !IsScoredAlertType("harsh_braking") || !IsScoredAlertType("idle_timeout") {
		t.Fatal("expected scored types")
	}
	if IsScoredAlertType("offline") || IsScoredAlertType("geofence_enter") {
		t.Fatal("expected non-scored types")
	}
}
