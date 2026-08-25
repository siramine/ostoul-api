package ingestion_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

type memBus struct {
	last  eventbus.Envelope
	count int
}

func (m *memBus) Publish(_ context.Context, evt eventbus.Envelope) error {
	m.last = evt
	m.count++
	return nil
}
func (m *memBus) Subscribe(eventbus.Subscription) error { return nil }
func (m *memBus) Close(context.Context) error           { return nil }

type stubLookup struct {
	prev  map[string]telemetry.HistorySample
	trips map[string]bool
	cold  map[string]bool
}

func (s *stubLookup) LastHistorySamples(context.Context, []telemetry.Position) (map[string]telemetry.HistorySample, error) {
	if s.prev == nil {
		return map[string]telemetry.HistorySample{}, nil
	}
	return s.prev, nil
}
func (s *stubLookup) ActiveTripVehicles(context.Context, []telemetry.Position) (map[string]bool, error) {
	if s.trips == nil {
		return map[string]bool{}, nil
	}
	return s.trips, nil
}
func (s *stubLookup) ColdChannelVehicles(context.Context, []telemetry.Position) (map[string]bool, error) {
	if s.cold == nil {
		return map[string]bool{}, nil
	}
	return s.cold, nil
}

type captureStore struct {
	last []telemetry.Position
}

func (c *captureStore) Insert(_ context.Context, p telemetry.Position) error {
	c.last = append(c.last, p)
	return nil
}
func (c *captureStore) InsertBatchWithEvents(_ context.Context, positions []telemetry.Position, _ []*eventbus.Envelope) error {
	c.last = append([]telemetry.Position{}, positions...)
	return nil
}

func TestPositionReceivedPayload_fatVsSlim(t *testing.T) {
	bus := &memBus{}
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	pos := telemetry.Position{
		ID: "pos_1", TenantID: "org_atlas", DeviceID: "dev_1", VehicleID: "veh_1",
		Lat: 33.5, Lng: -7.6, SpeedKmh: 40, Heading: 90, AltitudeM: 12,
		Ignition: boolPtr(true), RecordedAt: now,
		Attributes: map[string]any{
			"fuelLevel": 55.0, "temp": 3.0, "vendorJunk": "nope", "batteryLevel": 80.0,
		},
	}

	fat := &ingestion.Pipeline{Bus: bus, SlimPositionEvent: false}
	if err := fat.HandlePosition(context.Background(), pos); err != nil {
		t.Fatal(err)
	}
	attrs, _ := bus.last.Payload["attributes"].(map[string]any)
	if attrs["vendorJunk"] != "nope" || attrs["fuelLevel"] != 55.0 {
		t.Fatalf("fat payload should keep full attributes: %#v", attrs)
	}

	slim := &ingestion.Pipeline{Bus: bus, SlimPositionEvent: true}
	if err := slim.HandlePosition(context.Background(), pos); err != nil {
		t.Fatal(err)
	}
	attrs, _ = bus.last.Payload["attributes"].(map[string]any)
	if _, ok := attrs["vendorJunk"]; ok {
		t.Fatal("slim must drop vendorJunk")
	}
}

func TestHistoryGate_ParkedSkipsHistory(t *testing.T) {
	base := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	store := &captureStore{}
	bus := &memBus{}
	lookup := &stubLookup{prev: map[string]telemetry.HistorySample{
		"org\x00veh": {Lat: 33.5, Lng: -7.6, SpeedKmh: 0, At: base, Attrs: map[string]any{"fuelLevel": 50.0}},
	}}
	p := &ingestion.Pipeline{
		Store: store, Bus: bus,
		HistorySignificantChange: true,
		HistoryLookup:            lookup,
	}
	err := p.HandlePosition(context.Background(), telemetry.Position{
		ID: "pos_p", TenantID: "org", VehicleID: "veh", DeviceID: "d",
		Lat: 33.5, Lng: -7.6, SpeedKmh: 0, RecordedAt: base.Add(30 * time.Second),
		Attributes: map[string]any{"fuelLevel": 50.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.last) != 1 || !store.last[0].SkipHistory {
		t.Fatalf("expected SkipHistory, got %#v", store.last)
	}
	if bus.count != 0 {
		t.Fatalf("liveOnly must not publish, count=%d", bus.count)
	}
}

func TestHistoryGate_TripExceptionForcesHistory(t *testing.T) {
	base := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	store := &captureStore{}
	lookup := &stubLookup{
		prev:  map[string]telemetry.HistorySample{"org\x00veh": {Lat: 33.5, Lng: -7.6, At: base}},
		trips: map[string]bool{"org\x00veh": true},
	}
	p := &ingestion.Pipeline{
		Store: store, HistorySignificantChange: true, HistoryLookup: lookup,
	}
	err := p.HandlePosition(context.Background(), telemetry.Position{
		ID: "pos_t", TenantID: "org", VehicleID: "veh",
		Lat: 33.5, Lng: -7.6, SpeedKmh: 0, RecordedAt: base.Add(time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.last) != 1 || store.last[0].SkipHistory {
		t.Fatalf("active trip must not skip history: %#v", store.last)
	}
}

func TestHistoryGate_ColdExceptionForcesHistory(t *testing.T) {
	base := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	store := &captureStore{}
	lookup := &stubLookup{
		prev: map[string]telemetry.HistorySample{"org\x00veh": {Lat: 33.5, Lng: -7.6, At: base}},
		cold: map[string]bool{"org\x00veh": true},
	}
	p := &ingestion.Pipeline{
		Store: store, HistorySignificantChange: true, HistoryLookup: lookup,
	}
	err := p.HandlePosition(context.Background(), telemetry.Position{
		ID: "pos_c", TenantID: "org", VehicleID: "veh",
		Lat: 33.5, Lng: -7.6, SpeedKmh: 0, RecordedAt: base.Add(time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.last) != 1 || store.last[0].SkipHistory {
		t.Fatalf("active cold channel must not skip history: %#v", store.last)
	}
}

func boolPtr(v bool) *bool { return &v }
