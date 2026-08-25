package telemetry_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestSignificantHistoryChange(t *testing.T) {
	base := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	prev := telemetry.HistorySample{
		Lat: 33.5, Lng: -7.6, SpeedKmh: 0, At: base,
		Attrs: map[string]any{"fuelLevel": 50.0},
	}
	parked := telemetry.Position{
		Lat: 33.5, Lng: -7.6, SpeedKmh: 0, RecordedAt: base.Add(30 * time.Second),
		Attributes: map[string]any{"fuelLevel": 50.0},
	}
	if telemetry.SignificantHistoryChange(prev, true, parked, telemetry.HistoryGateConfig{}) {
		t.Fatal("parked 30s with no change must not sample")
	}
	if !telemetry.SignificantHistoryChange(prev, false, parked, telemetry.HistoryGateConfig{}) {
		t.Fatal("first sample must always history")
	}
	heartbeat := parked
	heartbeat.RecordedAt = base.Add(10 * time.Minute)
	if !telemetry.SignificantHistoryChange(prev, true, heartbeat, telemetry.HistoryGateConfig{}) {
		t.Fatal("heartbeat must sample")
	}
	moved := parked
	moved.Lat = 33.5003 // ~33m north
	if !telemetry.SignificantHistoryChange(prev, true, moved, telemetry.HistoryGateConfig{}) {
		t.Fatal("≥25m move must sample")
	}
	sped := parked
	sped.SpeedKmh = 5
	if !telemetry.SignificantHistoryChange(prev, true, sped, telemetry.HistoryGateConfig{}) {
		t.Fatal("speed delta ≥3 must sample")
	}
	ignOn := true
	ignOff := false
	prevIgn := prev
	prevIgn.Ignition = &ignOff
	curIgn := parked
	curIgn.Ignition = &ignOn
	if !telemetry.SignificantHistoryChange(prevIgn, true, curIgn, telemetry.HistoryGateConfig{}) {
		t.Fatal("ignition change must sample")
	}
	fuel := parked
	fuel.Attributes = map[string]any{"fuelLevel": 40.0}
	if !telemetry.SignificantHistoryChange(prev, true, fuel, telemetry.HistoryGateConfig{}) {
		t.Fatal("fuel change must sample")
	}
}
