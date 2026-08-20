package fuelanalytics_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
)

func TestScoreTelematicsMatch_LinkedTight(t *testing.T) {
	at := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	score := fuelanalytics.ScoreTelematicsMatch(fuelanalytics.TelematicsMatchInput{
		ReconciliationStatus: fuelanalytics.TransactionStatusMatched,
		Liters:               45,
		LoggedAt:             at,
		HasFill:              true,
		FillDetectedAt:       at.Add(10 * time.Minute),
		FillEstLiters:        44,
		FillLinked:           true,
	})
	if score < 80 {
		t.Fatalf("expected high score, got %d", score)
	}
}

func TestScoreTelematicsMatch_UnmatchedNoFill(t *testing.T) {
	score := fuelanalytics.ScoreTelematicsMatch(fuelanalytics.TelematicsMatchInput{
		ReconciliationStatus: fuelanalytics.TransactionStatusUnmatched,
		Liters:               60,
		LoggedAt:             time.Now().UTC(),
		HasFill:              false,
	})
	if score >= fuelanalytics.DefaultLowMatchThreshold {
		t.Fatalf("expected low score without fill, got %d", score)
	}
}

func TestEvaluateFraudFlags_HoursAndCap(t *testing.T) {
	policy := fuelanalytics.DefaultSpendPolicy("t1")
	policy.AllowedHoursStart = 6
	policy.AllowedHoursEnd = 22
	policy.MaxLitersPerTxn = 50

	flags := fuelanalytics.EvaluateFraudFlags(fuelanalytics.FraudEvalContext{
		Policy:      policy,
		Score:       40,
		ReconStatus: fuelanalytics.TransactionStatusUnmatched,
		LoggedAt:    time.Date(2026, 8, 20, 2, 0, 0, 0, time.UTC),
		Liters:      80,
	})
	want := map[string]bool{
		fuelanalytics.FlagUnmatched:          true,
		fuelanalytics.FlagLowTelematicsMatch: true,
		fuelanalytics.FlagOutsideHours:       true,
		fuelanalytics.FlagOverLiterCap:       true,
		fuelanalytics.FlagNoFillEvent:        true,
	}
	for _, f := range flags {
		if !want[f] {
			t.Fatalf("unexpected flag %s in %v", f, flags)
		}
		delete(want, f)
	}
	for f := range want {
		t.Fatalf("missing flag %s in %v", f, flags)
	}
}

func TestRiskFromFlags_CriticalGeofence(t *testing.T) {
	risk := fuelanalytics.RiskFromFlags([]string{
		fuelanalytics.FlagOutsideGeofence,
		fuelanalytics.FlagUnmatched,
	}, 30)
	if risk != fuelanalytics.FraudRiskCritical {
		t.Fatalf("got %s", risk)
	}
}

func TestIsOpenFraudCandidate(t *testing.T) {
	if !fuelanalytics.IsOpenFraudCandidate(fuelanalytics.FraudStatusOpen, fuelanalytics.TransactionStatusUnmatched, 90, nil) {
		t.Fatal("unmatched should be candidate")
	}
	if fuelanalytics.IsOpenFraudCandidate(fuelanalytics.FraudStatusResolved, fuelanalytics.TransactionStatusUnmatched, 10, []string{fuelanalytics.FlagUnmatched}) {
		t.Fatal("resolved should not be candidate")
	}
	if fuelanalytics.IsOpenFraudCandidate(fuelanalytics.FraudStatusOpen, fuelanalytics.TransactionStatusDismissed, 10, []string{fuelanalytics.FlagUnmatched}) {
		t.Fatal("dismissed recon should not be candidate")
	}
}
