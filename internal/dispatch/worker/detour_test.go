package worker_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/dispatch/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
)

type memBus struct {
	mu   sync.Mutex
	evts []eventbus.Envelope
}

func (b *memBus) Publish(_ context.Context, evt eventbus.Envelope) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.evts = append(b.evts, evt)
	return nil
}
func (b *memBus) Subscribe(eventbus.Subscription) error { return nil }
func (b *memBus) Close(context.Context) error           { return nil }

func (b *memBus) count(typ eventbus.Type) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, e := range b.evts {
		if e.Type == typ {
			n++
		}
	}
	return n
}

type memAlerts struct {
	mu      sync.Mutex
	created []alerts.Alert
}

func (a *memAlerts) Create(_ context.Context, al alerts.Alert) (alerts.Alert, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	al.ID = "al_" + al.Type
	a.created = append(a.created, al)
	return al, nil
}

type claimStore struct {
	mu   sync.Mutex
	seen map[string]bool
}

func newClaimStore() *claimStore {
	return &claimStore{seen: map[string]bool{}}
}

func (c *claimStore) Claim(_ context.Context, consumer, key string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := consumer + ":" + key
	if c.seen[k] {
		return false, nil
	}
	c.seen[k] = true
	return true, nil
}

type fakeDetourStore struct {
	settings dispatch.TenantSettings
	jobs     []dispatch.Job
	off      map[string]time.Time // jobID -> off_since
	dist     map[string]float64
}

func (f *fakeDetourStore) GetSettings(context.Context, string) (dispatch.TenantSettings, error) {
	return f.settings, nil
}
func (f *fakeDetourStore) ActiveJobsByVehicle(context.Context, string, string) ([]dispatch.Job, error) {
	return f.jobs, nil
}
func (f *fakeDetourStore) DetourOffSince(_ context.Context, _, jobID string) (time.Time, float64, bool, error) {
	since, ok := f.off[jobID]
	if !ok {
		return time.Time{}, 0, false, nil
	}
	return since, f.dist[jobID], true, nil
}
func (f *fakeDetourStore) MarkDetourOff(_ context.Context, _, jobID, _ string, distanceM float64, at time.Time) error {
	if f.off == nil {
		f.off = map[string]time.Time{}
		f.dist = map[string]float64{}
	}
	if _, ok := f.off[jobID]; !ok {
		f.off[jobID] = at
	}
	f.dist[jobID] = distanceM
	return nil
}
func (f *fakeDetourStore) ClearDetourOff(_ context.Context, _, jobID string) error {
	delete(f.off, jobID)
	delete(f.dist, jobID)
	return nil
}

func TestDetourDisabledNoop(t *testing.T) {
	bus := &memBus{}
	store := &fakeDetourStore{
		settings: dispatch.TenantSettings{DetourAlertEnabled: false, DetourCorridorRadiusM: 300, DetourMinMinutes: 1},
		jobs: []dispatch.Job{{
			ID: "job_1", VehicleID: "veh_1",
			Stops: []dispatch.Stop{
				{ID: "s1", Lat: 33.57, Lng: -7.59, Status: dispatch.StopPending},
				{ID: "s2", Lat: 33.58, Lng: -7.58, Status: dispatch.StopPending},
			},
		}},
	}
	w := &worker.DetourWorker{Store: store, Bus: bus, ClaimIdempotency: newClaimStore().Claim}
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		OccurredAt: time.Now().UTC(),
		Payload:    map[string]any{"vehicleId": "veh_1", "lat": 34.02, "lng": -6.84},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRouteDeviated) != 0 {
		t.Fatalf("expected no event when disabled")
	}
}

func TestDetourCorridorAfterDwell(t *testing.T) {
	bus := &memBus{}
	al := &memAlerts{}
	claim := newClaimStore()
	now := time.Now().UTC()
	store := &fakeDetourStore{
		settings: dispatch.TenantSettings{DetourAlertEnabled: true, DetourCorridorRadiusM: 300, DetourMinMinutes: 5},
		jobs: []dispatch.Job{{
			ID: "job_1", VehicleID: "veh_1", DriverID: "drv_1",
			Stops: []dispatch.Stop{
				{ID: "s1", Lat: 33.5731, Lng: -7.5898, Status: dispatch.StopPending},
				{ID: "s2", Lat: 33.5800, Lng: -7.5800, Status: dispatch.StopPending},
			},
		}},
		off:  map[string]time.Time{"job_1": now.Add(-6 * time.Minute)},
		dist: map[string]float64{"job_1": 10000},
	}
	// Pre-seed off_since via Mark path: set maps directly (already off for 6 min)
	w := &worker.DetourWorker{
		Store: store, Alerts: al, Bus: bus, ClaimIdempotency: claim.Claim,
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		OccurredAt: now,
		Payload:    map[string]any{"vehicleId": "veh_1", "lat": 34.0209, "lng": -6.8416},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRouteDeviated) != 1 {
		t.Fatalf("expected route.deviated, got %d", bus.count(eventbus.TypeRouteDeviated))
	}
	if len(al.created) != 1 || al.created[0].Type != "route_deviation" {
		t.Fatalf("expected route_deviation alert, got %+v", al.created)
	}
	// idempotent within same dwell bucket
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRouteDeviated) != 1 {
		t.Fatalf("duplicate route.deviated")
	}
}

func TestDetourClearsWhenBackOnCorridor(t *testing.T) {
	bus := &memBus{}
	now := time.Now().UTC()
	store := &fakeDetourStore{
		settings: dispatch.TenantSettings{DetourAlertEnabled: true, DetourCorridorRadiusM: 500, DetourMinMinutes: 5},
		jobs: []dispatch.Job{{
			ID: "job_1", VehicleID: "veh_1",
			Stops: []dispatch.Stop{
				{ID: "s1", Lat: 33.5731, Lng: -7.5898, Status: dispatch.StopPending},
				{ID: "s2", Lat: 33.5800, Lng: -7.5800, Status: dispatch.StopPending},
			},
		}},
		off:  map[string]time.Time{"job_1": now.Add(-10 * time.Minute)},
		dist: map[string]float64{"job_1": 9000},
	}
	w := &worker.DetourWorker{Store: store, Bus: bus, ClaimIdempotency: newClaimStore().Claim}
	midLat := (33.5731 + 33.5800) / 2
	midLng := (-7.5898 + -7.5800) / 2
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		OccurredAt: now,
		Payload:    map[string]any{"vehicleId": "veh_1", "lat": midLat, "lng": midLng},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.off["job_1"]; ok {
		t.Fatal("expected off state cleared when back on corridor")
	}
	if bus.count(eventbus.TypeRouteDeviated) != 0 {
		t.Fatal("should not alert on corridor")
	}
}
