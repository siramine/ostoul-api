package traccar

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestListPositions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/positions" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": 9, "deviceId": 1001, "latitude": 33.5, "longitude": -7.5, "speed": 10, "course": 90},
		})
	}))
	defer srv.Close()

	c := NewHTTPCommandClient(srv.URL, "tok")
	c.Client = srv.Client()
	items, err := c.ListPositions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].DeviceID != 1001 || items[0].ID != 9 {
		t.Fatalf("unexpected %#v", items)
	}
}

type captureInsertStore struct {
	got []telemetry.Position
}

func (c *captureInsertStore) Insert(_ context.Context, p telemetry.Position) error {
	c.got = append(c.got, p)
	return nil
}

func TestBackfillWorker_AppliesMappedSkipsUnmapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": 1, "deviceId": 1001, "latitude": 33.5, "longitude": -7.5, "speed": 1},
			{"id": 2, "deviceId": 9999, "latitude": 34.0, "longitude": -8.0, "speed": 2},
		})
	}))
	defer srv.Close()

	mapper := NewStubMapper()
	_ = mapper.Upsert(context.Background(), devices.Mapping{
		TenantID: "t1", OstoulDeviceID: "dev1", TraccarDeviceID: "1001", VehicleID: "veh1",
	})
	store := &captureInsertStore{}
	bridge := &Bridge{
		Mapper: mapper, Normalizer: DefaultNormalizer{},
		Pipeline: &ingestion.Pipeline{Store: store},
		Commands: NoopCommandClient{},
	}
	client := NewHTTPCommandClient(srv.URL, "tok")
	client.Client = srv.Client()
	w := &BackfillWorker{Client: client, Bridge: bridge, Interval: time.Hour}
	w.tick(context.Background(), nil)
	if len(store.got) != 1 {
		t.Fatalf("expected 1 applied, got %d (%#v)", len(store.got), store.got)
	}
	if store.got[0].VehicleID != "veh1" {
		t.Fatalf("vehicle %#v", store.got[0])
	}
}
