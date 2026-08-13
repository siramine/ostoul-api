package telemetry_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestAttrFloat(t *testing.T) {
	attrs := map[string]any{
		"fuelLevel": 72.5,
		"odo":       "91000",
	}
	if v, ok := telemetry.AttrFloat(attrs, "fuel", "fuelLevel"); !ok || v != 72.5 {
		t.Fatalf("fuelLevel: got %v %v", v, ok)
	}
	if v, ok := telemetry.AttrFloat(attrs, "odometer", "odo", "totalDistance"); !ok || v != 91000 {
		t.Fatalf("odo: got %v %v", v, ok)
	}
	if _, ok := telemetry.AttrFloat(attrs, "missing"); ok {
		t.Fatal("expected missing key")
	}
	if _, ok := telemetry.AttrFloat(nil, "fuel"); ok {
		t.Fatal("expected nil attrs")
	}
}

func TestAttrString(t *testing.T) {
	attrs := map[string]any{
		"address": map[string]any{"city": "Rabat"},
	}
	if v, ok := telemetry.AttrString(attrs, "city", "address.city"); !ok || v != "Rabat" {
		t.Fatalf("address.city: got %q %v", v, ok)
	}
	attrs["city"] = "Casablanca"
	if v, ok := telemetry.AttrString(attrs, "city", "address.city"); !ok || v != "Casablanca" {
		t.Fatalf("city preferred: got %q %v", v, ok)
	}
}

func TestEnrichFromAttributes(t *testing.T) {
	city, odo, fuel := telemetry.EnrichFromAttributes(map[string]any{
		"city":     "Tangier",
		"odometer": 120000,
		"fuel":     55,
	})
	if city == nil || *city != "Tangier" {
		t.Fatalf("city: %#v", city)
	}
	if odo == nil || *odo != 120000 {
		t.Fatalf("odo: %#v", odo)
	}
	if fuel == nil || *fuel != 55 {
		t.Fatalf("fuel: %#v", fuel)
	}

	city, odo, fuel = telemetry.EnrichFromAttributes(nil)
	if city != nil || odo != nil || fuel != nil {
		t.Fatalf("expected empty enrichment, got %#v %#v %#v", city, odo, fuel)
	}
}

func TestFuelLevelPct(t *testing.T) {
	if got := telemetry.FuelLevelPct(map[string]any{"fuelLevel": 80.0}); got == nil || *got != 80 {
		t.Fatalf("fuelLevel: %#v", got)
	}
	if got := telemetry.FuelLevelPct(map[string]any{"fuel": 12.0}); got == nil || *got != 12 {
		t.Fatalf("fuel: %#v", got)
	}
	if got := telemetry.FuelLevelPct(map[string]any{"fuelLevel": 150.0}); got != nil {
		t.Fatalf("out of range prefer key should not write: %#v", got)
	}
	if got := telemetry.FuelLevelPct(map[string]any{"fuel": 250.0}); got != nil {
		t.Fatalf("liters-like fuel ignored: %#v", got)
	}
	if got := telemetry.FuelLevelPct(map[string]any{"io89": 61.0}); got == nil || *got != 61 {
		t.Fatalf("io89: %#v", got)
	}
	// Prefer fuelLevel over fuel when both present.
	if got := telemetry.FuelLevelPct(map[string]any{"fuelLevel": 70.0, "fuel": 10.0}); got == nil || *got != 70 {
		t.Fatalf("prefer fuelLevel: %#v", got)
	}
}
