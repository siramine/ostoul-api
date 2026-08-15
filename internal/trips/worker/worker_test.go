package worker

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/trips"
)

type matchSaveRepo struct {
	savedKm   float64
	savedGeom [][]float64
	calls     int
	err       error
}

func (m *matchSaveRepo) SaveMatch(_ context.Context, _, _ string, km float64, geom [][]float64) error {
	m.calls++
	m.savedKm = km
	m.savedGeom = geom
	return m.err
}

type routeStub struct {
	res *routing.MatchResult
	err error
	n   int
}

func (s *routeStub) Enabled() bool { return true }
func (s *routeStub) Route(context.Context, string, []routing.LatLng, routing.RouteOpts) (*routing.RouteResult, error) {
	return nil, routing.ErrDisabled
}
func (s *routeStub) Table(context.Context, string, []routing.LatLng) (*routing.TableResult, error) {
	return nil, routing.ErrDisabled
}
func (s *routeStub) Match(context.Context, string, []routing.LatLng, routing.MatchOpts) (*routing.MatchResult, error) {
	s.n++
	return s.res, s.err
}
func (s *routeStub) Healthy(context.Context) bool { return true }

func TestPersistMatchOnComplete_OSRMOff(t *testing.T) {
	ended := time.Now().UTC()
	w := &TripWorker{Routing: nil}
	km, ok := w.persistMatchOnComplete(context.Background(), trips.Trip{
		ID: "trip_1", TenantID: "t1", EndedAt: &ended,
	})
	if ok || km != 0 {
		t.Fatalf("want skip when OSRM off, got %v %v", km, ok)
	}
}

func TestAsFloat(t *testing.T) {
	cases := []struct {
		in   any
		want float64
		ok   bool
	}{
		{float64(12.5), 12.5, true},
		{float32(3), 3, true},
		{int(7), 7, true},
		{int64(9), 9, true},
		{"nope", 0, false},
		{nil, 0, false},
	}
	for _, tc := range cases {
		got, ok := asFloat(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("asFloat(%v)=(%v,%v) want (%v,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// TestMatchTraceWiring_SavePath documents the finalize persist contract used by
// persistMatchOnComplete: Match → GeometryLngLat → SaveMatch(distance_km rewrite).
func TestMatchTraceWiring_SavePath(t *testing.T) {
	stub := &routeStub{res: &routing.MatchResult{
		DistanceM: 3500,
		Geometry: []routing.LatLng{
			{Lat: 33.57, Lng: -7.59},
			{Lat: 33.58, Lng: -7.58},
		},
	}}
	pts := []trips.RoutePoint{
		{Lat: 33.57, Lng: -7.59, T: time.Now()},
		{Lat: 33.58, Lng: -7.58, T: time.Now().Add(time.Minute)},
	}
	res, err := trips.MatchTrace(context.Background(), stub, pts)
	if err != nil || res == nil {
		t.Fatalf("match: %v %v", res, err)
	}
	geom := trips.GeometryLngLat(res)
	repo := &matchSaveRepo{}
	matchedKm := res.DistanceM / 1000
	if err := repo.SaveMatch(context.Background(), "t1", "trip_1", matchedKm, geom); err != nil {
		t.Fatal(err)
	}
	if repo.calls != 1 || repo.savedKm != 3.5 || len(repo.savedGeom) != 2 {
		t.Fatalf("save %+v", repo)
	}
}
