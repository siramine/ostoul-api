package fieldservice

import (
	"testing"
	"time"
)

func TestComputeSLAState(t *testing.T) {
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	duePast := now.Add(-time.Hour)
	dueSoon := now.Add(time.Hour)
	dueOK := now.Add(5 * time.Hour)

	cases := []struct {
		name                 string
		status               string
		due                  *time.Time
		hasBreach, hasRescue bool
		want                 string
	}{
		{"none", "assigned", nil, false, false, SLAStateNone},
		{"ok", "assigned", &dueOK, false, false, SLAStateOK},
		{"due_soon", "in_progress", &dueSoon, false, false, SLAStateDueSoon},
		{"live_breached", "assigned", &duePast, false, false, SLAStateBreached},
		{"durable_breach", "assigned", &dueOK, true, false, SLAStateBreached},
		{"rescued", "completed", &duePast, true, true, SLAStateRescued},
		{"completed_on_time", "completed", &dueOK, false, false, SLAStateOK},
		{"cancelled_past", "cancelled", &duePast, false, false, SLAStateOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeSLAState(tc.status, tc.due, now, tc.hasBreach, tc.hasRescue)
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
