package telemetry_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestFilterAttributesKeepAllowlisted(t *testing.T) {
	got := telemetry.FilterAttributesKeepAllowlisted(map[string]any{
		"fuelLevel":    72.0,
		"temp":         4.5,
		"vendorJunk":   "drop-me",
		"unknownIo999": 1,
		"source":       "mobile_driver",
		"runId":        "srn_1",
		"batteryLevel": 40.0,
	})
	if got == nil {
		t.Fatal("expected filtered map")
	}
	if _, ok := got["vendorJunk"]; ok {
		t.Fatal("vendorJunk must be dropped")
	}
	if _, ok := got["unknownIo999"]; ok {
		t.Fatal("unknownIo999 must be dropped")
	}
	if got["fuelLevel"] != 72.0 || got["temp"] != 4.5 || got["source"] != "mobile_driver" ||
		got["runId"] != "srn_1" || got["batteryLevel"] != 40.0 {
		t.Fatalf("unexpected keep set: %#v", got)
	}
	if telemetry.FilterAttributesKeepAllowlisted(nil) != nil {
		t.Fatal("nil in → nil out")
	}
	if telemetry.FilterAttributesKeepAllowlisted(map[string]any{"x": 1}) != nil {
		t.Fatal("no allowlisted keys → nil")
	}

	kept, dropped := telemetry.FilterAttributesKeepAllowlistedCounted(map[string]any{
		"fuelLevel": 1.0, "junk": true, "more": 2,
	})
	if kept["fuelLevel"] != 1.0 || dropped != 2 {
		t.Fatalf("counted: kept=%#v dropped=%d", kept, dropped)
	}
}
