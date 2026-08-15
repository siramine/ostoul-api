package construction_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestEngineHoursAttrKeys(t *testing.T) {
	h := telemetry.EngineHours(map[string]any{"engineHours": 42.0})
	if h == nil || *h != 42 {
		t.Fatalf("got %v", h)
	}
	if telemetry.EngineHours(map[string]any{"engineHours": -1}) != nil {
		t.Fatal("reject negative")
	}
}

func TestSourceConstants(t *testing.T) {
	if construction.SourceCAN != "can" || construction.SourceEstimated != "estimated" {
		t.Fatal("source constants")
	}
}

func TestInSchedule(t *testing.T) {
	at := time.Date(2026, 8, 15, 10, 30, 0, 0, time.UTC)
	if !construction.InSchedule("07:00", "18:00", "UTC", at) {
		t.Fatal("expected in schedule")
	}
	late := time.Date(2026, 8, 15, 20, 0, 0, 0, time.UTC)
	if construction.InSchedule("07:00", "18:00", "UTC", late) {
		t.Fatal("expected after hours")
	}
	// Overnight
	night := time.Date(2026, 8, 15, 23, 0, 0, 0, time.UTC)
	if !construction.InSchedule("22:00", "06:00", "UTC", night) {
		t.Fatal("overnight should be in schedule")
	}
}
