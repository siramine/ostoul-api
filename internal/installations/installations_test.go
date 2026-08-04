package installations

import (
	"testing"
	"time"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to string
		ok       bool
	}{
		{StatusDraft, StatusInProgress, true},
		{StatusDraft, StatusPassed, false},
		{StatusInProgress, StatusPassed, true},
		{StatusInProgress, StatusFailed, true},
		{StatusPassed, StatusInProgress, false},
		{StatusFailed, StatusPassed, false},
	}
	for _, c := range cases {
		if got := CanTransition(c.from, c.to); got != c.ok {
			t.Fatalf("%s -> %s: got %v want %v", c.from, c.to, got, c.ok)
		}
	}
}

func TestEvalSignalStep(t *testing.T) {
	now := time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC)
	fresh := now.Add(-2 * time.Minute)
	stale := now.Add(-30 * time.Minute)
	lat, lng := 33.5, -7.6
	on := true
	off := false

	ok, has := EvalSignalStep(StepComms, SignalSnapshot{Presence: "online"}, now)
	if !ok || !has {
		t.Fatalf("comms online: ok=%v has=%v", ok, has)
	}
	ok, has = EvalSignalStep(StepGPS, SignalSnapshot{LastPositionAt: &fresh, Lat: &lat, Lng: &lng}, now)
	if !ok || !has {
		t.Fatalf("gps fresh: ok=%v has=%v", ok, has)
	}
	ok, has = EvalSignalStep(StepGPS, SignalSnapshot{LastPositionAt: &stale, Lat: &lat, Lng: &lng}, now)
	if ok || !has {
		t.Fatalf("gps stale: ok=%v has=%v", ok, has)
	}
	ok, has = EvalSignalStep(StepExtPower, SignalSnapshot{}, now)
	if ok || has {
		t.Fatalf("ext power missing: ok=%v has=%v", ok, has)
	}
	ok, has = EvalSignalStep(StepExtPower, SignalSnapshot{ExtPower: &on}, now)
	if !ok || !has {
		t.Fatalf("ext power on: ok=%v has=%v", ok, has)
	}
	ok, has = EvalSignalStep(StepIgnition, SignalSnapshot{Ignition: &off}, now)
	if ok || !has {
		t.Fatalf("ignition off: ok=%v has=%v", ok, has)
	}
}

func TestValidStepID(t *testing.T) {
	if !ValidStepID(StepAssign) {
		t.Fatal("assign valid")
	}
	if ValidStepID("unknown") {
		t.Fatal("unknown invalid")
	}
}

func TestDefaultChecklist(t *testing.T) {
	cl := DefaultChecklist()
	if len(cl) != 10 {
		t.Fatalf("want 10 steps got %d", len(cl))
	}
	if PhotoCount(cl) != 0 {
		t.Fatal("no photos yet")
	}
}
