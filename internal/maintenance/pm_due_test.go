package maintenance

import (
	"testing"
	"time"
)

func TestClassifyWorkOrderUrgency(t *testing.T) {
	now := time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		status string
		due    string
		want   string
	}{
		{"completed ignored", "completed", "2026-08-01", ""},
		{"status overdue", "overdue", "", PMDueUrgencyOverdue},
		{"status due-soon", "due-soon", "", PMDueUrgencyDueSoon},
		{"past due date", "scheduled", "2026-08-10", PMDueUrgencyOverdue},
		{"due within window", "scheduled", "2026-08-25", PMDueUrgencyDueSoon},
		{"future outside window", "scheduled", "2026-09-15", ""},
		{"empty due", "scheduled", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyWorkOrderUrgency(tc.status, tc.due, 14, now)
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestWorkOrderOpen(t *testing.T) {
	if WorkOrderOpen("completed") || WorkOrderOpen("cancelled") {
		t.Fatal("terminal statuses should not be open")
	}
	if !WorkOrderOpen("in-progress") || !WorkOrderOpen("scheduled") {
		t.Fatal("active statuses should be open")
	}
}
