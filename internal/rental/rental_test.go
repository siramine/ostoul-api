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
