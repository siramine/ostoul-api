package postgres

import (
	"testing"
	"time"
)

func TestJobWindow_scheduled(t *testing.T) {
	start := time.Date(2026, 8, 13, 8, 0, 0, 0, time.UTC)
	end := time.Date(2026, 8, 13, 16, 0, 0, 0, time.UTC)
	from, to := jobWindow(jobMeta{
		Status:         "completed",
		CreatedAt:      start.Add(-time.Hour),
		ScheduledStart: &start,
		ScheduledEnd:   &end,
		UpdatedAt:      end.Add(time.Minute),
	})
	if !from.Equal(start) || !to.Equal(end) {
		t.Fatalf("got from=%v to=%v", from, to)
	}
}

func TestJobWindow_inProgressUsesNowCap(t *testing.T) {
	start := time.Now().UTC().Add(-2 * time.Hour)
	end := time.Now().UTC().Add(2 * time.Hour)
	from, to := jobWindow(jobMeta{
		Status:         "in_progress",
		CreatedAt:      start,
		ScheduledStart: &start,
		ScheduledEnd:   &end,
		UpdatedAt:      start,
	})
	if !from.Equal(start.UTC()) {
		t.Fatalf("from=%v want %v", from, start)
	}
	if to.After(time.Now().UTC().Add(time.Minute)) {
		t.Fatalf("to should be capped near now, got %v", to)
	}
	if to.Before(from) {
		t.Fatalf("to before from")
	}
}
