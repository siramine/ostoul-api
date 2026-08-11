package worker_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/internal/rental/worker"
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

func (b *memBus) Close(context.Context) error { return nil }

func (b *memBus) types() []eventbus.Type {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]eventbus.Type, len(b.evts))
	for i, e := range b.evts {
		out[i] = e.Type
	}
	return out
}

func (b *memBus) count(typ eventbus.Type) int {
	n := 0
	for _, t := range b.types() {
		if t == typ {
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
	mu    sync.Mutex
	seen  map[string]bool
	allow bool // when false, always deny (already claimed)
}

func newClaimStore() *claimStore {
	return &claimStore{seen: map[string]bool{}, allow: true}
}

func (c *claimStore) Claim(_ context.Context, consumer, key string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.allow {
		return false, nil
	}
	k := consumer + ":" + key
	if c.seen[k] {
		return false, nil
	}
	c.seen[k] = true
	return true, nil
}

type fakeLimitsRental struct {
	agreement rental.Agreement
	found     bool
	plan      rental.RatePlan
	distance  float64
	breaches  []rental.RecordBreachInput
	created   bool // RecordBreach created flag
}

func (f *fakeLimitsRental) FindActiveByVehicle(context.Context, string, string, time.Time) (rental.Agreement, bool, error) {
	return f.agreement, f.found, nil
}
func (f *fakeLimitsRental) GetRatePlan(context.Context, string, string) (rental.RatePlan, error) {
	return f.plan, nil
}
func (f *fakeLimitsRental) TripDistanceSinceCheckout(context.Context, string, string) (float64, error) {
	return f.distance, nil
}
func (f *fakeLimitsRental) RecordBreach(_ context.Context, _ string, in rental.RecordBreachInput) (rental.LimitBreach, bool, error) {
	f.breaches = append(f.breaches, in)
	if !f.created {
		return rental.LimitBreach{ID: "rlb_1", Kind: in.Kind}, true, nil
	}
	return rental.LimitBreach{}, false, nil
}

type fakeGeo struct {
	byID map[string]geofences.Geofence
}

func (g *fakeGeo) Get(_ context.Context, _, id string) (geofences.Geofence, error) {
	gf, ok := g.byID[id]
	if !ok {
		return geofences.Geofence{}, context.Canceled
	}
	return gf, nil
}

func TestLimitsWorkerMileageExceeded(t *testing.T) {
	limitKm := 100.0
	rentalFake := &fakeLimitsRental{
		found: true,
		agreement: rental.Agreement{
			ID: "rag_1", CustomerID: "rcu_1", VehicleID: "veh_1", RatePlanID: "rrp_1",
			MileageLimitKm: &limitKm, Status: rental.StatusActive,
		},
		plan:     rental.RatePlan{IncludedKmPerDay: 50},
		distance: 250,
		created:  false,
	}
	bus := &memBus{}
	al := &memAlerts{}
	claims := newClaimStore()
	w := &worker.LimitsWorker{
		Rental: rentalFake, Alerts: al, Bus: bus,
		ClaimIdempotency: claims.Claim,
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypeTripEnded, TenantID: "org_a",
		IdempotencyKey: "trip:1", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "tripId": "trp_1"},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRentalMileageExceeded) != 1 {
		t.Fatalf("expected mileage event, got %v", bus.types())
	}
	if len(al.created) != 1 || al.created[0].Type != "rental_mileage_exceeded" {
		t.Fatalf("alert=%+v", al.created)
	}
	// Idempotent second claim
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRentalMileageExceeded) != 1 {
		t.Fatalf("expected no duplicate mileage event, got %v", bus.types())
	}
}

func TestLimitsWorkerGeofenceViolated(t *testing.T) {
	rentalFake := &fakeLimitsRental{
		found: true,
		agreement: rental.Agreement{
			ID: "rag_1", CustomerID: "rcu_1", VehicleID: "veh_1",
			GeofenceIDs: []string{"geo_allowed"}, Status: rental.StatusActive,
		},
	}
	bus := &memBus{}
	claims := newClaimStore()
	w := &worker.LimitsWorker{
		Rental: rentalFake, Alerts: &memAlerts{}, Bus: bus,
		ClaimIdempotency: claims.Claim,
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypeGeofenceExited, TenantID: "org_a",
		IdempotencyKey: "gf:1", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "geofenceId": "geo_allowed", "lat": 33.0, "lng": -7.0},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRentalGeofenceViolated) != 1 {
		t.Fatalf("expected geofence event, got %v", bus.types())
	}
}

func TestLimitsWorkerRegionViolated(t *testing.T) {
	lat, lng, radius := 33.0, -7.0, 500.0
	rentalFake := &fakeLimitsRental{
		found: true,
		agreement: rental.Agreement{
			ID: "rag_1", CustomerID: "rcu_1", VehicleID: "veh_1",
			GeofenceIDs: []string{"geo_1"}, Status: rental.StatusActive,
		},
	}
	bus := &memBus{}
	claims := newClaimStore()
	w := &worker.LimitsWorker{
		Rental: rentalFake, Alerts: &memAlerts{}, Bus: bus,
		Geo: &fakeGeo{byID: map[string]geofences.Geofence{
			"geo_1": {ID: "geo_1", Shape: geofences.ShapeCircle, CenterLat: &lat, CenterLng: &lng, RadiusM: &radius, Active: true},
		}},
		ClaimIdempotency: claims.Claim,
	}
	// Far outside circle
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		IdempotencyKey: "pos:1", OccurredAt: time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC),
		Payload: map[string]any{"vehicleId": "veh_1", "lat": 34.5, "lng": -6.0},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRentalRegionViolated) != 1 {
		t.Fatalf("expected region event, got %v", bus.types())
	}
}

type fakeOverdueRental struct {
	due      []rental.OverdueAgreement
	breaches []rental.RecordBreachInput
	created  bool
}

func (f *fakeOverdueRental) ListDueOverdue(context.Context, int) ([]rental.OverdueAgreement, error) {
	return f.due, nil
}
func (f *fakeOverdueRental) RecordBreach(_ context.Context, _ string, in rental.RecordBreachInput) (rental.LimitBreach, bool, error) {
	f.breaches = append(f.breaches, in)
	if f.created {
		return rental.LimitBreach{}, false, nil
	}
	return rental.LimitBreach{ID: "rlb_overdue", Kind: in.Kind}, true, nil
}

func TestOverdueWorkerEmits(t *testing.T) {
	end := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	grace := end.Add(30 * time.Minute)
	rentalFake := &fakeOverdueRental{
		due: []rental.OverdueAgreement{{
			Agreement: rental.Agreement{
				ID: "rag_5", TenantID: "org_a", CustomerID: "rcu_1", VehicleID: "veh_1",
				EndAt: &end,
			},
			GraceEndsAt: grace,
		}},
	}
	bus := &memBus{}
	al := &memAlerts{}
	claims := newClaimStore()
	w := &worker.OverdueWorker{
		Rental: rentalFake, Alerts: al, Bus: bus,
		ClaimIdempotency: claims.Claim,
	}
	if err := w.TickForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRentalOverdue) != 1 {
		t.Fatalf("expected overdue event, got %v", bus.types())
	}
	if len(al.created) != 1 || al.created[0].Type != "rental_overdue" {
		t.Fatalf("alert=%+v", al.created)
	}
	// Second tick: claim denies duplicate
	if err := w.TickForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeRentalOverdue) != 1 {
		t.Fatalf("expected no duplicate overdue, got %v", bus.types())
	}
}
