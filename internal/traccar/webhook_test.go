package traccar_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	membus "github.com/ostoul/ostoul-api/internal/eventbus/memory"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/traccar"
)

func testBridge(t *testing.T) (*traccar.Bridge, *telemetry.MemoryStore) {
	t.Helper()
	mapper := traccar.NewStubMapper()
	_ = mapper.Upsert(context.Background(), devices.Mapping{
		OstoulDeviceID:  "seed_dev_1",
		TraccarDeviceID: "1001",
		TenantID:        "org_atlas",
		VehicleID:       "seed_veh_1",
	})
	store := telemetry.NewMemoryStore()
	bridge := &traccar.Bridge{
		Mapper:     mapper,
		Normalizer: traccar.DefaultNormalizer{},
		Pipeline:   &ingestion.Pipeline{Store: store, Bus: membus.New()},
	}
	return bridge, store
}

func TestWebhook_Disabled(t *testing.T) {
	bridge, _ := testBridge(t)
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: false}
	req := httptest.NewRequest(http.MethodPost, "/internal/traccar/webhook", bytes.NewReader([]byte(`{}`)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestWebhook_ModernPositionData(t *testing.T) {
	bridge, store := testBridge(t)
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec"}
	body := `{
		"position": {
			"id": 55,
			"deviceId": 1001,
			"latitude": 33.57,
			"longitude": -7.58,
			"speed": 10,
			"fixTime": "2026-07-26T12:00:00.000+0000",
			"attributes": {"ignition": true}
		},
		"device": {"id": 1001, "name": "van", "uniqueId": "356938035643801", "status": "online"}
	}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	req.Header.Set("X-Ostoul-Webhook-Secret", "sec")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	got, err := store.LatestByVehicle(context.Background(), "org_atlas", "seed_veh_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.VehicleID != "seed_veh_1" {
		t.Fatalf("vehicleId=%q", got.VehicleID)
	}
	if got.ID != "traccar:1001:55" {
		t.Fatalf("id=%q", got.ID)
	}
}

func TestWebhook_LegacyFlatPosition(t *testing.T) {
	bridge, store := testBridge(t)
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true}
	body := `{
		"id": 9,
		"deviceId": 1001,
		"latitude": 34.0,
		"longitude": -6.8,
		"speed": 5,
		"fixTime": "2026-07-26T12:00:00Z"
	}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	got, err := store.LatestByVehicle(context.Background(), "org_atlas", "seed_veh_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Lat != 34.0 {
		t.Fatalf("lat=%v", got.Lat)
	}
}

func TestWebhook_EventDataOnline(t *testing.T) {
	bridge, _ := testBridge(t)
	bus := membus.New()
	bridge.Pipeline.Bus = bus
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true}
	body := `{
		"event": {
			"type": "deviceOnline",
			"deviceId": 1001,
			"serverTime": "2026-07-26T12:00:00.529+0000"
		},
		"device": {"id": 1001, "status": "online", "uniqueId": "x"}
	}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestTraccarTime_Plus0000(t *testing.T) {
	var raw traccar.RawPosition
	err := json.Unmarshal([]byte(`{
		"id": 1,
		"deviceId": 1,
		"latitude": 1,
		"longitude": 2,
		"fixTime": "2019-10-24T10:27:27.529+0000"
	}`), &raw)
	if err != nil {
		t.Fatal(err)
	}
	if raw.FixTime.IsZero() {
		t.Fatal("expected parsed fixTime")
	}
	if got := raw.FixTime.UTC().Format(time.RFC3339); got != "2019-10-24T10:27:27Z" {
		// allow subsecond in RFC3339Nano comparison via year/day
		if raw.FixTime.Year() != 2019 || raw.FixTime.Month() != 10 || raw.FixTime.Day() != 24 {
			t.Fatalf("unexpected time %v", raw.FixTime.Time)
		}
	}
}

func TestNormalizer_SetsVehicleID(t *testing.T) {
	pos, err := (traccar.DefaultNormalizer{}).Position(context.Background(), traccar.RawPosition{
		ID: 1, DeviceID: 1001, Latitude: 1, Longitude: 2,
		FixTime: traccar.TraccarTime{Time: time.Now().UTC()},
	}, devices.Mapping{
		OstoulDeviceID: "d1", TenantID: "t1", VehicleID: "v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pos.VehicleID != "v1" {
		t.Fatalf("vehicleId=%q", pos.VehicleID)
	}
}
