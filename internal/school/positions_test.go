package school

import (
	"testing"
	"time"
)

func TestPositionIDFromIdempotencyKeyStable(t *testing.T) {
	a := PositionIDFromIdempotencyKey("org_a", "key-1")
	b := PositionIDFromIdempotencyKey("org_a", "key-1")
	c := PositionIDFromIdempotencyKey("org_a", "key-2")
	if a != b {
		t.Fatalf("expected stable id, got %q vs %q", a, b)
	}
	if a == c {
		t.Fatalf("expected different keys to differ")
	}
	if len(a) != 4+22 || a[:4] != "pos_" {
		t.Fatalf("unexpected id format %q", a)
	}
}

func TestShouldDemotePhoneFix(t *testing.T) {
	now := time.Date(2026, 8, 12, 8, 0, 0, 0, time.UTC)
	phone := now.Add(-5 * time.Second)
	freshTracker := now.Add(-2 * time.Second)
	staleTracker := now.Add(-2 * time.Minute)

	if !ShouldDemotePhoneFix(freshTracker, phone, now) {
		t.Fatal("expected demote when tracker fresher within window")
	}
	if ShouldDemotePhoneFix(staleTracker, phone, now) {
		t.Fatal("expected keep phone when tracker outside window")
	}
	if ShouldDemotePhoneFix(time.Time{}, phone, now) {
		t.Fatal("expected keep phone when no tracker")
	}
	newerPhone := now
	olderTracker := now.Add(-10 * time.Second)
	if ShouldDemotePhoneFix(olderTracker, newerPhone, now) {
		t.Fatal("expected keep phone when phone is newer than tracker")
	}
}

func TestPhoneTrackingAllowed(t *testing.T) {
	if PhoneTrackingAllowed(PositionSourceTracker) {
		t.Fatal("tracker should reject")
	}
	if !PhoneTrackingAllowed(PositionSourcePhone) || !PhoneTrackingAllowed(PositionSourceHybrid) {
		t.Fatal("phone/hybrid should allow")
	}
	if !PhoneTrackingAllowed("") {
		t.Fatal("empty should default hybrid allow")
	}
}

func TestEffectivePositionSource(t *testing.T) {
	if got := EffectivePositionSource(PositionSourceHybrid, PositionSourcePhone); got != PositionSourcePhone {
		t.Fatalf("override: got %s", got)
	}
	if got := EffectivePositionSource(PositionSourceTracker, ""); got != PositionSourceTracker {
		t.Fatalf("tenant: got %s", got)
	}
	if got := EffectivePositionSource("", ""); got != PositionSourceHybrid {
		t.Fatalf("default: got %s", got)
	}
}

func TestMobileDriverIMEI(t *testing.T) {
	if got := MobileDriverIMEI("veh_1"); got != "MOBILE-veh_1" {
		t.Fatalf("got %q", got)
	}
}
