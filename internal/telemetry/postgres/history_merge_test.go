package postgres

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestMergeHistoryByTime(t *testing.T) {
	t0 := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	cold := []telemetry.Position{
		{ID: "c1", RecordedAt: t0},
		{ID: "c2", RecordedAt: t0.Add(time.Minute)},
	}
	hot := []telemetry.Position{
		{ID: "h0", RecordedAt: t0.Add(time.Minute)}, // duplicate edge — drop
		{ID: "h1", RecordedAt: t0.Add(2 * time.Minute)},
	}
	got := mergeHistoryByTime(cold, hot)
	if len(got) != 3 || got[2].ID != "h1" {
		t.Fatalf("got %#v", got)
	}
	if len(mergeHistoryByTime(nil, hot)) != 2 {
		t.Fatal("nil cold")
	}
	if len(mergeHistoryByTime(cold, nil)) != 2 {
		t.Fatal("nil hot")
	}
}
