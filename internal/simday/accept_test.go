package simday

import (
	"strings"
	"testing"
)

func TestFailedNamesAndFormat(t *testing.T) {
	checks := []Check{
		{Name: "positions_ingested", OK: true, Detail: "count=10"},
		{Name: "trips_started", OK: false, Detail: "count=0"},
	}
	failed := FailedNames(checks)
	if len(failed) != 1 || failed[0] != "trips_started" {
		t.Fatalf("FailedNames=%v", failed)
	}
	out := FormatChecks(checks)
	for _, part := range []string{"PASS", "FAIL", "positions_ingested", "trips_started"} {
		if !strings.Contains(out, part) {
			t.Fatalf("FormatChecks missing %q: %q", part, out)
		}
	}
}
