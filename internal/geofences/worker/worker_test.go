package worker

import "testing"

func TestGeofenceTick(t *testing.T) {
	cases := []struct {
		name           string
		was, inside    bool
		transitionOnly bool
		wantUpsert     bool
		wantEdge       string
	}{
		{"legacy stay outside", false, false, false, true, ""},
		{"legacy stay inside", true, true, false, true, ""},
		{"legacy enter", false, true, false, true, "entered"},
		{"legacy exit", true, false, false, true, "exited"},
		{"transition stay outside", false, false, true, false, ""},
		{"transition stay inside", true, true, true, false, ""},
		{"transition enter", false, true, true, true, "entered"},
		{"transition exit", true, false, true, true, "exited"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			upsert, edge := geofenceTick(tc.was, tc.inside, tc.transitionOnly)
			if upsert != tc.wantUpsert || edge != tc.wantEdge {
				t.Fatalf("upsert=%v edge=%q want upsert=%v edge=%q", upsert, edge, tc.wantUpsert, tc.wantEdge)
			}
		})
	}
}
