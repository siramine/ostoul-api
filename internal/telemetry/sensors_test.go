package telemetry_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestTempC(t *testing.T) {
	if got := telemetry.TempC(map[string]any{"temp": 4.5}); got == nil || *got != 4.5 {
		t.Fatalf("temp: %#v", got)
	}
	if got := telemetry.TempC(map[string]any{"temperature": -18.0}); got == nil || *got != -18 {
		t.Fatalf("temperature: %#v", got)
	}
	// Prefer temp over temperature.
	if got := telemetry.TempC(map[string]any{"temp": 2.0, "temperature": 9.0}); got == nil || *got != 2 {
		t.Fatalf("prefer temp: %#v", got)
	}
	if got := telemetry.TempC(map[string]any{"temp": 150.0}); got != nil {
		t.Fatalf("out of range: %#v", got)
	}
	if got := telemetry.TempC(nil); got != nil {
		t.Fatal("nil attrs")
	}
}

func TestHumidityPct(t *testing.T) {
	if got := telemetry.HumidityPct(map[string]any{"humidity": 55.0}); got == nil || *got != 55 {
		t.Fatalf("humidity: %#v", got)
	}
	if got := telemetry.HumidityPct(map[string]any{"humidity": 120.0}); got != nil {
		t.Fatalf("clamp reject: %#v", got)
	}
}

func TestDoorOpen(t *testing.T) {
	if got := telemetry.DoorOpen(map[string]any{"door": true}); got == nil || !*got {
		t.Fatalf("door true: %#v", got)
	}
	if got := telemetry.DoorOpen(map[string]any{"doorOpen": 0.0}); got == nil || *got {
		t.Fatalf("doorOpen 0: %#v", got)
	}
	if got := telemetry.DoorOpen(map[string]any{"door": "open"}); got == nil || !*got {
		t.Fatalf("door open string: %#v", got)
	}
	if got := telemetry.DoorOpen(map[string]any{}); got != nil {
		t.Fatal("missing")
	}
}

func TestEngineHours(t *testing.T) {
	if got := telemetry.EngineHours(map[string]any{"engineHours": 1234.5}); got == nil || *got != 1234.5 {
		t.Fatalf("engineHours: %#v", got)
	}
	if got := telemetry.EngineHours(map[string]any{"engine_hours": -1.0}); got != nil {
		t.Fatalf("negative: %#v", got)
	}
}

func TestSensorSilent(t *testing.T) {
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	if !telemetry.SensorSilent(nil, now, time.Minute) {
		t.Fatal("nil should be silent")
	}
	fresh := now.Add(-10 * time.Second)
	if telemetry.SensorSilent(&fresh, now, time.Minute) {
		t.Fatal("fresh should not be silent")
	}
	old := now.Add(-2 * time.Hour)
	if !telemetry.SensorSilent(&old, now, time.Hour) {
		t.Fatal("old should be silent")
	}
}

func TestBucketFloatSamples(t *testing.T) {
	base := time.Date(2026, 8, 13, 10, 0, 0, 0, time.UTC)
	pts := telemetry.BucketFloatSamples([]telemetry.FloatSample{
		{At: base.Add(1 * time.Minute), Value: 4},
		{At: base.Add(2 * time.Minute), Value: 6},
		{At: base.Add(20 * time.Minute), Value: 8},
	}, 15*time.Minute)
	if len(pts) != 2 {
		t.Fatalf("buckets: %#v", pts)
	}
	if pts[0].Avg != 5 || pts[0].Samples != 2 {
		t.Fatalf("first bucket: %#v", pts[0])
	}
	if pts[1].Avg != 8 || pts[1].Samples != 1 {
		t.Fatalf("second bucket: %#v", pts[1])
	}
}

func TestMergeDoorIntervals(t *testing.T) {
	base := time.Date(2026, 8, 13, 10, 0, 0, 0, time.UTC)
	got := telemetry.MergeDoorIntervals([]telemetry.DoorSample{
		{At: base, Open: true},
		{At: base.Add(2 * time.Minute), Open: true},
		{At: base.Add(5 * time.Minute), Open: false},
		{At: base.Add(40 * time.Minute), Open: true},
		{At: base.Add(42 * time.Minute), Open: true},
	}, 15*time.Minute)
	if len(got) != 2 {
		t.Fatalf("intervals: %#v", got)
	}
	if !got[0].From.Equal(base) || !got[0].To.Equal(base.Add(5*time.Minute)) {
		t.Fatalf("first: %#v", got[0])
	}
	if !got[1].From.Equal(base.Add(40*time.Minute)) || !got[1].To.Equal(base.Add(42*time.Minute)) {
		t.Fatalf("second: %#v", got[1])
	}
}

func TestParseBucketDuration(t *testing.T) {
	d, label, err := telemetry.ParseBucketDuration("")
	if err != nil || d != 15*time.Minute || label != "15m" {
		t.Fatalf("default: %v %s %v", d, label, err)
	}
	if _, _, err := telemetry.ParseBucketDuration("2h"); err == nil {
		t.Fatal("expected invalid bucket")
	}
}

func TestExtractFloat(t *testing.T) {
	attrs := map[string]any{"tempC": 3.0, "fuelLevel": 40.0}
	if got := telemetry.ExtractFloat(telemetry.ChannelTempC, attrs); got == nil || *got != 3 {
		t.Fatalf("temp: %#v", got)
	}
	if got := telemetry.ExtractFloat(telemetry.ChannelDoorOpen, attrs); got != nil {
		t.Fatal("door is not float channel")
	}
}
