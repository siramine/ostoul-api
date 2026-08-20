package telemetry_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestFaultCodes(t *testing.T) {
	t.Parallel()
	codes, ok := telemetry.FaultCodes(nil)
	if ok || codes != nil {
		t.Fatalf("nil attrs: got %v %v", codes, ok)
	}
	codes, ok = telemetry.FaultCodes(map[string]any{"batteryLevel": 80})
	if ok {
		t.Fatalf("no fault key should be absent, got %v", codes)
	}
	codes, ok = telemetry.FaultCodes(map[string]any{"dtc": "P0300, p0420"})
	if !ok || len(codes) != 2 || codes[0] != "P0300" || codes[1] != "P0420" {
		t.Fatalf("csv: got %v ok=%v", codes, ok)
	}
	codes, ok = telemetry.FaultCodes(map[string]any{"faultCodes": []any{"C0035", "P0300"}})
	if !ok || len(codes) != 2 || codes[0] != "C0035" {
		t.Fatalf("array: got %v", codes)
	}
	codes, ok = telemetry.FaultCodes(map[string]any{"dtcs": ""})
	if !ok || len(codes) != 0 {
		t.Fatalf("cleared: got %v ok=%v", codes, ok)
	}
}

func TestFaultCodesDiff(t *testing.T) {
	t.Parallel()
	added, removed := telemetry.FaultCodesDiff([]string{"P0300", "P0420"}, []string{"P0300", "U0100"})
	if len(added) != 1 || added[0] != "U0100" {
		t.Fatalf("added=%v", added)
	}
	if len(removed) != 1 || removed[0] != "P0420" {
		t.Fatalf("removed=%v", removed)
	}
}
