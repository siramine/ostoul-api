package dispatch

import "testing"

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to string
		ok       bool
	}{
		{StatusDraft, StatusUnassigned, true},
		{StatusDraft, StatusAssigned, false},
		{StatusUnassigned, StatusAssigned, true},
		{StatusAssigned, StatusInProgress, true},
		{StatusInProgress, StatusCompleted, true},
		{StatusInProgress, StatusFailed, true},
		{StatusCompleted, StatusInProgress, false},
		{StatusAssigned, StatusCancelled, true},
	}
	for _, c := range cases {
		if got := CanTransition(c.from, c.to); got != c.ok {
			t.Fatalf("%s -> %s: got %v want %v", c.from, c.to, got, c.ok)
		}
	}
}

func TestHasBlockingGate(t *testing.T) {
	cases := []struct {
		name     string
		blockers []Blocker
		want     bool
	}{
		{name: "empty", blockers: nil, want: false},
		{name: "warn only", blockers: []Blocker{{Code: "outside_shift", Severity: "warn"}}, want: false},
		{name: "hard block", blockers: []Blocker{{Code: "dvir_oos", Severity: "block"}}, want: true},
		{name: "warn then block", blockers: []Blocker{
			{Code: "outside_shift", Severity: "warn"},
			{Code: "blocking_work_order", Severity: "block"},
		}, want: true},
		{name: "block then warn", blockers: []Blocker{
			{Code: "vehicle_status", Severity: "block"},
			{Code: "outside_shift", Severity: "warn"},
		}, want: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HasBlockingGate(c.blockers); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}
