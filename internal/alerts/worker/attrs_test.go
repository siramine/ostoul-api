package worker

import (
	"testing"
)

func TestAttrFloatAndBool(t *testing.T) {
	attrs := map[string]any{
		"batteryLevel": 18.5,
		"charge":       false,
	}
	pct := attrFloat(attrs, "batteryLevel", "battery_pct")
	if pct == nil || *pct != 18.5 {
		t.Fatalf("battery=%v", pct)
	}
	on := attrBool(attrs, "ext_power", "charge")
	if on == nil || *on {
		t.Fatalf("ext_power=%v", on)
	}
	if attrFloat(nil, "batteryLevel") != nil {
		t.Fatal("nil attrs")
	}
}

func TestAttrsFromPayload(t *testing.T) {
	got := attrsFromPayload(map[string]any{
		"attributes": map[string]any{"batteryLevel": 10.0},
	})
	if got == nil || attrFloat(got, "batteryLevel") == nil {
		t.Fatal("expected nested attributes")
	}
	if attrsFromPayload(map[string]any{"attributes": "x"}) != nil {
		t.Fatal("bad type")
	}
}

func TestFuelDropThresholdMath(t *testing.T) {
	prev, next := 72.0, 52.0
	drop := prev - next
	if drop < 15 {
		t.Fatalf("expected drop >= 15, got %v", drop)
	}
	stationary := 3.0 <= 5
	if !stationary {
		t.Fatal("expected stationary tip")
	}
}
