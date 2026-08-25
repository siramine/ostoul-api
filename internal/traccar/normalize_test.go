package traccar_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/traccar"
)

func TestDefaultNormalizer_AttrAllowlist(t *testing.T) {
	mapping := devices.Mapping{
		OstoulDeviceID: "dev_1",
		TenantID:       "org_atlas",
		VehicleID:      "veh_1",
	}
	raw := traccar.RawPosition{
		ID:        9,
		DeviceID:  42,
		Latitude:  33.5,
		Longitude: -7.6,
		Speed:     10,
		FixTime:   traccar.TraccarTime{Time: time.Now().UTC()},
		Attributes: map[string]any{
			"ignition":     true,
			"fuelLevel":    61.0,
			"temp":         4.0,
			"vendorJunk":   "drop",
			"unknownIo999": 1,
		},
	}

	off := traccar.DefaultNormalizer{}
	pos, err := off.Position(context.Background(), raw, mapping)
	if err != nil {
		t.Fatal(err)
	}
	if pos.Attributes["vendorJunk"] != "drop" || pos.Attributes["fuelLevel"] != 61.0 {
		t.Fatalf("flag off must keep full attrs: %#v", pos.Attributes)
	}
	if pos.Ignition == nil || !*pos.Ignition {
		t.Fatal("ignition")
	}

	reg := observ.NewRegistry("test")
	on := traccar.DefaultNormalizer{AttrAllowlist: true, Metrics: reg}
	pos, err = on.Position(context.Background(), raw, mapping)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pos.Attributes["vendorJunk"]; ok {
		t.Fatal("allowlist must drop vendorJunk")
	}
	if _, ok := pos.Attributes["unknownIo999"]; ok {
		t.Fatal("allowlist must drop unknownIo999")
	}
	if pos.Attributes["fuelLevel"] != 61.0 || pos.Attributes["temp"] != 4.0 {
		t.Fatalf("must keep product keys: %#v", pos.Attributes)
	}

	rr := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rr.Body.String(), "ostoul_traccar_attrs_dropped_total") {
		t.Fatalf("expected dropped metric, got:\n%s", rr.Body.String())
	}
}
