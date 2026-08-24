package v1

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestEnrichSupportPositionsIncludesPlate(t *testing.T) {
	items := []telemetry.Position{{
		ID: "vcs:v1", TenantID: "org_acme", VehicleID: "v1", Lat: 33.5, Lng: -7.6,
		RecordedAt: time.Now().UTC(),
	}}
	plates := map[string]string{"v1": "12345-A-67"}
	out := enrichSupportPositions(items, plates)
	if len(out) != 1 || out[0].Plate != "12345-A-67" {
		t.Fatalf("plate enrichment: %+v", out)
	}
	b, err := json.Marshal(out[0])
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["plate"] != "12345-A-67" {
		t.Fatalf("json plate: %v", m["plate"])
	}
}

func TestEnrichSupportDevicesIncludesPlate(t *testing.T) {
	items := []devices.Device{{ID: "dev_1", TenantID: "org_acme", VehicleID: "v1", IMEI: "123"}}
	plates := map[string]string{"v1": "12345-A-67"}
	out := enrichSupportDevices(items, plates)
	if len(out) != 1 || out[0].Plate != "12345-A-67" {
		t.Fatalf("device plate: %+v", out)
	}
}
