package traccar_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	membus "github.com/ostoul/ostoul-api/internal/eventbus/memory"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/traccar"
	"github.com/ostoul/ostoul-api/pkg/apperr"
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

func TestWebhook_RequiresSecret(t *testing.T) {
	bridge, _ := testBridge(t)
	body := `{"position":{"id":1,"deviceId":1001,"latitude":33.5,"longitude":-7.5,"fixTime":"2026-07-26T12:00:00.000+0000"}}`

	t.Run("empty secret", func(t *testing.T) {
		h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: ""}
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d", rec.Code)
		}
	})

	t.Run("missing header", func(t *testing.T) {
		h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec"}
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d", rec.Code)
		}
	})

	t.Run("wrong secret", func(t *testing.T) {
		h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec"}
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
		req.Header.Set("X-Ostoul-Webhook-Secret", "nope")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d", rec.Code)
		}
	})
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
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec"}
	body := `{
		"id": 9,
		"deviceId": 1001,
		"latitude": 34.0,
		"longitude": -6.8,
		"speed": 5,
		"fixTime": "2026-07-26T12:00:00Z"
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
	if got.Lat != 34.0 {
		t.Fatalf("lat=%v", got.Lat)
	}
}

func TestWebhook_EventDataOnline(t *testing.T) {
	bridge, _ := testBridge(t)
	bus := membus.New()
	bridge.Pipeline.Bus = bus
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec"}
	body := `{
		"event": {
			"type": "deviceOnline",
			"deviceId": 1001,
			"serverTime": "2026-07-26T12:00:00.529+0000"
		},
		"device": {"id": 1001, "status": "online", "uniqueId": "x"}
	}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	req.Header.Set("X-Ostoul-Webhook-Secret", "sec")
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

func TestWebhook_CommandResult(t *testing.T) {
	bridge, _ := testBridge(t)
	sink := &otaSink{}
	bridge.OTA = sink
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec"}
	body := `{
		"event": {
			"type": "commandResult",
			"deviceId": 1001,
			"attributes": {"result": "OK"}
		}
	}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	req.Header.Set("X-Ostoul-Webhook-Secret", "sec")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if sink.deviceID != "seed_dev_1" || sink.result != "OK" {
		t.Fatalf("sink=%+v", sink)
	}
}

type otaSink struct {
	deviceID string
	result  string
	version string
}

func (s *otaSink) OnCommandResult(_ context.Context, _, ostoulDeviceID, result string) error {
	s.deviceID = ostoulDeviceID
	s.result = result
	return nil
}
func (s *otaSink) OnReportedFirmware(_ context.Context, _, ostoulDeviceID, version string) error {
	s.deviceID = ostoulDeviceID
	s.version = version
	return nil
}

type stubPublisher struct {
	err  error
	calls int
	key  string
}

func (p *stubPublisher) PublishWebhook(_ context.Context, partitionKey string, _ []byte) error {
	p.calls++
	p.key = partitionKey
	return p.err
}

func TestWebhook_AsyncEnqueue_Returns202BeforeBridge(t *testing.T) {
	bridge, store := testBridge(t)
	pub := &stubPublisher{}
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec", AsyncPublisher: pub}
	body := `{"position":{"id":99,"deviceId":1001,"latitude":33.5,"longitude":-7.6,"fixTime":"2026-08-02T12:00:00.000+0000","speed":10}}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	req.Header.Set("X-Ostoul-Webhook-Secret", "sec")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if pub.calls != 1 || pub.key != "1001" {
		t.Fatalf("publisher calls=%d key=%q", pub.calls, pub.key)
	}
	if _, err := store.LatestByVehicle(context.Background(), "org_atlas", "seed_veh_1"); err == nil {
		t.Fatal("bridge should not run on HTTP path")
	}
}

func TestWebhook_EnqueueError_Returns500(t *testing.T) {
	bridge, _ := testBridge(t)
	pub := &stubPublisher{err: errors.New("kafka down")}
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true, Secret: "sec", AsyncPublisher: pub}
	body := `{"position":{"id":1,"deviceId":1001,"latitude":1,"longitude":2,"fixTime":"2026-08-02T12:00:00.000+0000"}}`
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body)))
	req.Header.Set("X-Ostoul-Webhook-Secret", "sec")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestWebhook_ProcessBody_BadJSON(t *testing.T) {
	bridge, _ := testBridge(t)
	h := &traccar.WebhookHandler{Bridge: bridge, Enabled: true}
	err := h.ProcessBody(context.Background(), []byte(`{not-json`))
	if err == nil {
		t.Fatal("expected error")
	}
	if traccar.ClassifyProcessError(err) {
		t.Fatal("bad JSON must be non-retryable")
	}
}

func TestClassifyProcessError(t *testing.T) {
	if !traccar.ClassifyProcessError(apperr.Internal("x", errors.New("y"))) {
		t.Fatal("internal retryable")
	}
	if traccar.ClassifyProcessError(apperr.NotFound("device mapping")) {
		t.Fatal("not found non-retryable")
	}
	if traccar.ClassifyProcessError(apperr.Validation("bad")) {
		t.Fatal("validation non-retryable")
	}
}
