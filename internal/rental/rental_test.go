package rental_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/rental"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to string
		ok       bool
	}{
		{rental.StatusDraft, rental.StatusReserved, true},
		{rental.StatusDraft, rental.StatusCancelled, true},
		{rental.StatusDraft, rental.StatusActive, false},
		{rental.StatusReserved, rental.StatusActive, true},
		{rental.StatusReserved, rental.StatusCancelled, true},
		{rental.StatusActive, rental.StatusClosed, true},
		{rental.StatusActive, rental.StatusReturned, true},
		{rental.StatusActive, rental.StatusStolen, true},
		{rental.StatusStolen, rental.StatusClosed, true},
		{rental.StatusStolen, rental.StatusActive, true},
		{rental.StatusStolen, rental.StatusReturned, false},
		{rental.StatusReturned, rental.StatusClosed, true},
		{rental.StatusClosed, rental.StatusActive, false},
		{rental.StatusCancelled, rental.StatusDraft, false},
	}
	for _, tc := range cases {
		if got := rental.CanTransition(tc.from, tc.to); got != tc.ok {
			t.Fatalf("%s→%s: got %v want %v", tc.from, tc.to, got, tc.ok)
		}
	}
}

func TestEffectiveMileageLimitKm(t *testing.T) {
	start := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(48 * time.Hour)
	explicit := 500.0
	a := rental.Agreement{StartAt: &start, EndAt: &end, MileageLimitKm: &explicit}
	got, ok := rental.EffectiveMileageLimitKm(a, 100, end)
	if !ok || got != 500 {
		t.Fatalf("explicit: got %v %v", got, ok)
	}
	a.MileageLimitKm = nil
	got, ok = rental.EffectiveMileageLimitKm(a, 100, end)
	if !ok || got != 200 {
		t.Fatalf("derived 2d: got %v %v want 200", got, ok)
	}
	got, ok = rental.EffectiveMileageLimitKm(a, 0, end)
	if ok {
		t.Fatalf("no limit expected, got %v", got)
	}
}

func TestGraceEndsAt(t *testing.T) {
	end := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	a := rental.Agreement{EndAt: &end, OverdueGraceMinutes: 30}
	got, ok := rental.GraceEndsAt(a)
	if !ok || !got.Equal(end.Add(30*time.Minute)) {
		t.Fatalf("got %v %v", got, ok)
	}
	a.EndAt = nil
	if _, ok := rental.GraceEndsAt(a); ok {
		t.Fatal("expected false without endAt")
	}
}

func TestBuildUsageCharges(t *testing.T) {
	start := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC)
	checkoutAt := start
	returnedAt := end.Add(3 * time.Hour) // 3h overtime
	a := rental.Agreement{
		ID: "rag_1", Status: rental.StatusReturned, StartAt: &start, EndAt: &end, Currency: "MAD",
	}
	plan := rental.RatePlan{
		DailyCents: 45000, OvertimeCents: 8000, ExcessKmCents: 150, IncludedKmPerDay: 200, Currency: "MAD",
	}
	co := &rental.Checkout{CheckedOutAt: checkoutAt}
	ret := &rental.Return{ReturnedAt: returnedAt}
	damage := []rental.DamageReport{{
		ID: "rdm_1", Currency: "MAD",
		CostLines: []rental.DamageCostLine{{Label: "Bumper", AmountCents: 12000}},
	}}

	lines := rental.BuildUsageCharges(a, plan, co, ret, 450, damage, returnedAt)
	byKind := map[string]rental.UsageChargeDraft{}
	for _, l := range lines {
		byKind[l.Kind] = l
	}
	base, ok := byKind[rental.ChargeBase]
	if !ok || base.Quantity != 3 || base.AmountCents != 3*45000 {
		t.Fatalf("base: %+v", base)
	}
	ex, ok := byKind[rental.ChargeExcessKm]
	// Included = includedKmPerDay × 2 days (StartAt→EndAt) = 400; excess 50 → 7500.
	if !ok || ex.AmountCents != 7500 {
		t.Fatalf("excess: %+v want amount 7500", ex)
	}
	ot, ok := byKind[rental.ChargeOvertime]
	if !ok || ot.Quantity != 3 || ot.AmountCents != 3*8000 {
		t.Fatalf("overtime: %+v", ot)
	}
	dmg, ok := byKind[rental.ChargeDamage]
	if !ok || dmg.AmountCents != 12000 || dmg.Label != "Bumper" {
		t.Fatalf("damage: %+v", dmg)
	}
}

func TestBuildUsageChargesHourlyBase(t *testing.T) {
	start := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	a := rental.Agreement{StartAt: &start, Currency: "EUR"}
	plan := rental.RatePlan{HourlyCents: 5000, Currency: "EUR"}
	co := &rental.Checkout{CheckedOutAt: start}
	ret := &rental.Return{ReturnedAt: start.Add(90 * time.Minute)}
	lines := rental.BuildUsageCharges(a, plan, co, ret, 0, nil, ret.ReturnedAt)
	if len(lines) != 1 || lines[0].Kind != rental.ChargeBase || lines[0].Quantity != 2 || lines[0].AmountCents != 10000 {
		t.Fatalf("hourly base: %+v", lines)
	}
}

func TestCeilDaysHours(t *testing.T) {
	if rental.CeilDays(25*time.Hour) != 2 {
		t.Fatal("ceil days")
	}
	if rental.CeilHours(90*time.Minute) != 2 {
		t.Fatal("ceil hours")
	}
	if rental.CeilDays(0) != 0 || rental.CeilHours(0) != 0 {
		t.Fatal("zero")
	}
}

func TestOverallScoreAndCompletedCount(t *testing.T) {
	if got := rental.OverallScore(5, 4, 5, 3); got != 4.25 {
		t.Fatalf("overall: got %v want 4.25", got)
	}
	if rental.ValidRating(0) || rental.ValidRating(6) || !rental.ValidRating(1) {
		t.Fatal("valid rating")
	}
	if rental.ShouldIncrementCompleted(rental.StatusReturned, rental.StatusClosed) {
		t.Fatal("returned→closed should not increment")
	}
	if !rental.ShouldIncrementCompleted(rental.StatusActive, rental.StatusReturned) {
		t.Fatal("active→returned should increment")
	}
	if !rental.ShouldIncrementCompleted(rental.StatusStolen, rental.StatusClosed) {
		t.Fatal("stolen→closed should increment")
	}
	if rental.NormalizeDamageStatus("") != rental.DamageNone {
		t.Fatal("empty damage defaults to none")
	}
	if rental.NormalizeDamageStatus("MAJOR") != rental.DamageMajor {
		t.Fatal("major")
	}
	if rental.NormalizeDamageStatus("oops") != "" {
		t.Fatal("invalid damage")
	}
}
