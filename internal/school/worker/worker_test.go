package worker_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/school/worker"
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

type fakeBoarding struct {
	run        school.Run
	passengers []string
	boarded    map[string]bool
	noShows    []string
}

func (f *fakeBoarding) GetRun(context.Context, string, string) (school.Run, error) {
	return f.run, nil
}
func (f *fakeBoarding) ListStopPassengers(context.Context, string, string) ([]string, error) {
	return f.passengers, nil
}
func (f *fakeBoarding) StudentBoardedOrExcused(_ context.Context, _, _, studentID string) (bool, error) {
	return f.boarded[studentID], nil
}
func (f *fakeBoarding) MarkNoShow(_ context.Context, _, _, studentID, _ string) error {
	f.noShows = append(f.noShows, studentID)
	f.boarded[studentID] = true
	return nil
}

type fakeSafety struct {
	settings school.TenantSettings
	run      school.Run
	found    bool
	points   []school.Point
	stops    []school.RunStop
	targets  []school.PickupTarget
	gids     []string
}

func (f *fakeSafety) GetSettings(context.Context, string) (school.TenantSettings, error) {
	return f.settings, nil
}
func (f *fakeSafety) FindInProgressRunByVehicle(context.Context, string, string) (school.Run, bool, error) {
	return f.run, f.found, nil
}
func (f *fakeSafety) ListRunRoutePoints(context.Context, string, string) ([]school.Point, error) {
	return f.points, nil
}
func (f *fakeSafety) ListRunStops(context.Context, string, string) ([]school.RunStop, error) {
	return f.stops, nil
}
func (f *fakeSafety) ListPendingPickupTargets(context.Context, string, string) ([]school.PickupTarget, error) {
	return f.targets, nil
}
func (f *fakeSafety) ListGuardiansPreferringArrival(context.Context, string, string) ([]string, error) {
	return f.gids, nil
}

func TestBoardingMissedPickup(t *testing.T) {
	bus := &memBus{}
	al := &memAlerts{}
	claim := newClaimStore()
	store := &fakeBoarding{
		run:        school.Run{ID: "srn_1", VehicleID: "veh_1", DriverID: "drv_1"},
		passengers: []string{"sst_1", "sst_2"},
		boarded:    map[string]bool{"sst_1": true},
	}
	w := &worker.BoardingWorker{
		Store: store, Alerts: al, Bus: bus,
		ClaimIdempotency: claim.Claim,
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypeSchoolStopDeparted, TenantID: "org_a",
		IdempotencyKey: "depart:srn_1:ssp_1", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"runId": "srn_1", "stopId": "ssp_1", "vehicleId": "veh_1"},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolMissedPickup) != 1 {
		t.Fatalf("expected 1 missed_pickup, got %d", bus.count(eventbus.TypeSchoolMissedPickup))
	}
	if len(al.created) != 1 || al.created[0].Type != "school_missed_pickup" {
		t.Fatalf("expected school_missed_pickup alert, got %+v", al.created)
	}
	if len(store.noShows) != 1 || store.noShows[0] != "sst_2" {
		t.Fatalf("expected no_show for sst_2, got %v", store.noShows)
	}
	// idempotent re-handle
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolMissedPickup) != 1 {
		t.Fatalf("duplicate missed_pickup after re-handle")
	}
}

func TestDeviationSkipStop(t *testing.T) {
	bus := &memBus{}
	al := &memAlerts{}
	claim := newClaimStore()
	store := &fakeSafety{
		settings: school.TenantSettings{CorridorRadiusM: 200},
		stops: []school.RunStop{
			{StopID: "ssp_1", Seq: 0, Status: school.StopPending},
			{StopID: "ssp_2", Seq: 1, Status: school.StopArrived},
		},
	}
	w := &worker.DeviationWorker{
		Store: store, Alerts: al, Bus: bus, ClaimIdempotency: claim.Claim,
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypeSchoolStopArrived, TenantID: "org_a",
		IdempotencyKey: "arrive:srn_1:ssp_2", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"runId": "srn_1", "stopId": "ssp_2", "vehicleId": "veh_1"},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolRouteDeviated) != 1 {
		t.Fatalf("expected route_deviated, got %d", bus.count(eventbus.TypeSchoolRouteDeviated))
	}
	if len(al.created) != 1 || al.created[0].Type != "school_route_deviation" {
		t.Fatalf("expected school_route_deviation, got %+v", al.created)
	}
}

func TestDeviationCorridor(t *testing.T) {
	bus := &memBus{}
	al := &memAlerts{}
	claim := newClaimStore()
	store := &fakeSafety{
		settings: school.TenantSettings{CorridorRadiusM: 100},
		run:      school.Run{ID: "srn_1", VehicleID: "veh_1", DriverID: "drv_1", Status: school.RunInProgress},
		found:    true,
		points: []school.Point{
			{Lat: 33.57, Lng: -7.59},
			{Lat: 33.58, Lng: -7.60},
		},
	}
	w := &worker.DeviationWorker{
		Store: store, Alerts: al, Bus: bus, ClaimIdempotency: claim.Claim,
	}
	// Far from corridor (~Casablanca vs Rabat area)
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		IdempotencyKey: "pos:1", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "lat": 34.02, "lng": -6.83},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolRouteDeviated) != 1 {
		t.Fatalf("expected corridor deviation, got %d", bus.count(eventbus.TypeSchoolRouteDeviated))
	}
}

func TestArrivalImminent(t *testing.T) {
	bus := &memBus{}
	claim := newClaimStore()
	store := &fakeSafety{
		settings: school.TenantSettings{ArrivalImminentM: 500},
		run:      school.Run{ID: "srn_1", VehicleID: "veh_1", Status: school.RunInProgress},
		found:    true,
		targets: []school.PickupTarget{
			{StudentID: "sst_1", StopID: "ssp_1", Lat: 33.573, Lng: -7.589},
		},
		gids: []string{"sgu_1"},
	}
	w := &worker.ArrivalWorker{
		Store: store, Bus: bus, ClaimIdempotency: claim.Claim,
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		IdempotencyKey: "pos:arr", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "lat": 33.5735, "lng": -7.5895, "speedKmh": 30.0},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolArrivalImminent) != 1 {
		t.Fatalf("expected arrival_imminent, got %d", bus.count(eventbus.TypeSchoolArrivalImminent))
	}
	// second position same student is idempotent
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolArrivalImminent) != 1 {
		t.Fatal("duplicate arrival_imminent")
	}
}

type stubRouteClient struct {
	enabled bool
	res     *routing.RouteResult
	err     error
}

func (s *stubRouteClient) Enabled() bool { return s.enabled }
func (s *stubRouteClient) Route(context.Context, string, []routing.LatLng, routing.RouteOpts) (*routing.RouteResult, error) {
	return s.res, s.err
}
func (s *stubRouteClient) Healthy(context.Context) bool { return s.enabled && s.err == nil }
func (s *stubRouteClient) Match(context.Context, string, []routing.LatLng, routing.MatchOpts) (*routing.MatchResult, error) {
	return nil, routing.ErrDisabled
}
func (s *stubRouteClient) Table(context.Context, string, []routing.LatLng) (*routing.TableResult, error) {
	return nil, routing.ErrDisabled
}

func TestArrivalImminent_OSRMUsesRoadDistance(t *testing.T) {
	bus := &memBus{}
	claim := newClaimStore()
	// Crow-flies ~55m (under 500m haversine threshold), but OSRM reports 2000m (over threshold).
	store := &fakeSafety{
		settings: school.TenantSettings{ArrivalImminentM: 500},
		run:      school.Run{ID: "srn_1", VehicleID: "veh_1", Status: school.RunInProgress},
		found:    true,
		targets: []school.PickupTarget{
			{StudentID: "sst_1", StopID: "ssp_1", Lat: 33.573, Lng: -7.589},
		},
		gids: []string{"sgu_1"},
	}
	w := &worker.ArrivalWorker{
		Store: store, Bus: bus, ClaimIdempotency: claim.Claim,
		Routing: &stubRouteClient{
			enabled: true,
			res:     &routing.RouteResult{DistanceM: 2000, DurationS: 180},
		},
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		IdempotencyKey: "pos:arr-osrm-far", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "lat": 33.5735, "lng": -7.5895, "speedKmh": 30.0},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolArrivalImminent) != 0 {
		t.Fatal("OSRM road distance over threshold must not fire arrival_imminent")
	}

	// Road distance under threshold → fire with OSRM distance/duration.
	claim2 := newClaimStore()
	bus2 := &memBus{}
	w2 := &worker.ArrivalWorker{
		Store: store, Bus: bus2, ClaimIdempotency: claim2.Claim,
		Routing: &stubRouteClient{
			enabled: true,
			res:     &routing.RouteResult{DistanceM: 250, DurationS: 90},
		},
	}
	evt.IdempotencyKey = "pos:arr-osrm-near"
	if err := w2.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus2.count(eventbus.TypeSchoolArrivalImminent) != 1 {
		t.Fatalf("expected arrival with OSRM near, got %d", bus2.count(eventbus.TypeSchoolArrivalImminent))
	}
	bus2.mu.Lock()
	payload := bus2.evts[0].Payload
	bus2.mu.Unlock()
	if dist, _ := payload["distanceM"].(float64); dist != 250 {
		t.Fatalf("distanceM=%v want 250", dist)
	}
}

func TestArrivalImminent_OSRMDownFallsBackHaversine(t *testing.T) {
	bus := &memBus{}
	claim := newClaimStore()
	store := &fakeSafety{
		settings: school.TenantSettings{ArrivalImminentM: 500},
		run:      school.Run{ID: "srn_1", VehicleID: "veh_1", Status: school.RunInProgress},
		found:    true,
		targets: []school.PickupTarget{
			{StudentID: "sst_1", StopID: "ssp_1", Lat: 33.573, Lng: -7.589},
		},
		gids: []string{"sgu_1"},
	}
	w := &worker.ArrivalWorker{
		Store: store, Bus: bus, ClaimIdempotency: claim.Claim,
		Routing: &stubRouteClient{enabled: true, err: routing.ErrNoRoute},
	}
	evt := eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "org_a",
		IdempotencyKey: "pos:arr-fallback", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "lat": 33.5735, "lng": -7.5895, "speedKmh": 30.0},
	}
	if err := w.Handle(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeSchoolArrivalImminent) != 1 {
		t.Fatalf("haversine fallback should still fire, got %d", bus.count(eventbus.TypeSchoolArrivalImminent))
	}
}

func TestGeoCorridor(t *testing.T) {
	pts := []school.Point{{Lat: 0, Lng: 0}, {Lat: 0, Lng: 0.01}}
	d := school.DistanceToPolylineM(0.001, 0.005, pts)
	if d > 200 {
		t.Fatalf("expected near corridor, got %.1f m", d)
	}
	far := school.DistanceToPolylineM(1, 1, pts)
	if far < 1000 {
		t.Fatalf("expected far from corridor, got %.1f m", far)
	}
}
