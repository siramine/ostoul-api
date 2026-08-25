package trips

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
)

func TestApplyStoredMatch(t *testing.T) {
	km := 12.5
	trip := Trip{
		MatchedDistanceKm: &km,
		MatchedGeometry:   [][]float64{{-7.59, 33.57}, {-7.58, 33.58}},
	}
	route := Route{TripID: "t1", Points: []RoutePoint{{Lat: 1, Lng: 2}}}
	if !ApplyStoredMatch(&route, trip) {
		t.Fatal("expected stored match")
	}
	if route.Source != "osrm_match" {
		t.Fatalf("source %q", route.Source)
	}
	if route.MatchedDistanceM != 12500 {
		t.Fatalf("distanceM %v", route.MatchedDistanceM)
	}
	if len(route.MatchedGeometry) != 2 {
		t.Fatalf("geom %v", route.MatchedGeometry)
	}
	if ApplyStoredMatch(&route, Trip{}) {
		t.Fatal("empty trip should not apply")
	}
}

func TestHasStoredMatch(t *testing.T) {
	if (Trip{MatchedGeometry: [][]float64{{1, 2}}}).HasStoredMatch() {
		t.Fatal("need >=2 points")
	}
	if !(Trip{MatchedGeometry: [][]float64{{1, 2}, {3, 4}}}).HasStoredMatch() {
		t.Fatal("want true")
	}
}

func TestPreferMatchedPlayback(t *testing.T) {
	ended := time.Now().UTC().Add(-8 * 24 * time.Hour)
	old := Trip{
		EndedAt:         &ended,
		MatchedGeometry: [][]float64{{-7.59, 33.57}, {-7.58, 33.58}},
	}
	if !PreferMatchedPlayback(old, 0) {
		t.Fatal("want prefer for old matched trip")
	}
	recentEnd := time.Now().UTC().Add(-time.Hour)
	recent := Trip{EndedAt: &recentEnd, MatchedGeometry: old.MatchedGeometry}
	if PreferMatchedPlayback(recent, 7*24*time.Hour) {
		t.Fatal("recent trip should use crumbs")
	}
	if PreferMatchedPlayback(Trip{EndedAt: &ended}, 0) {
		t.Fatal("no match geometry")
	}
	pts := RoutePointsFromMatch(old)
	if len(pts) != 2 || pts[0].Lng != -7.59 || pts[0].Lat != 33.57 {
		t.Fatalf("points %#v", pts)
	}
}

type matchStub struct {
	res *routing.MatchResult
	err error
	n   int
}

func (s *matchStub) Enabled() bool { return true }
func (s *matchStub) Route(context.Context, string, []routing.LatLng, routing.RouteOpts) (*routing.RouteResult, error) {
	return nil, routing.ErrDisabled
}
func (s *matchStub) Table(context.Context, string, []routing.LatLng) (*routing.TableResult, error) {
	return nil, routing.ErrDisabled
}
func (s *matchStub) Match(context.Context, string, []routing.LatLng, routing.MatchOpts) (*routing.MatchResult, error) {
	s.n++
	return s.res, s.err
}
func (s *matchStub) Healthy(context.Context) bool { return true }

func TestMatchTrace_DisabledAndFailure(t *testing.T) {
	pts := []RoutePoint{
		{Lat: 33.57, Lng: -7.59, T: time.Now()},
		{Lat: 33.58, Lng: -7.58, T: time.Now().Add(time.Minute)},
	}
	res, err := MatchTrace(context.Background(), nil, pts)
	if err != nil || res != nil {
		t.Fatalf("disabled: got %v %v", res, err)
	}

	stub := &matchStub{err: errors.New("down")}
	res, err = MatchTrace(context.Background(), stub, pts)
	if res != nil {
		t.Fatal("want nil on error")
	}
	if err == nil {
		t.Fatal("want error")
	}
	if stub.n != 1 {
		t.Fatalf("calls %d", stub.n)
	}
}

func TestMatchTrace_Ok(t *testing.T) {
	stub := &matchStub{res: &routing.MatchResult{
		DistanceM: 2100,
		Geometry:  []routing.LatLng{{Lat: 33.5705, Lng: -7.5905}, {Lat: 33.5805, Lng: -7.5805}},
	}}
	pts := []RoutePoint{
		{Lat: 33.57, Lng: -7.59, T: time.Now()},
		{Lat: 33.58, Lng: -7.58, T: time.Now().Add(time.Minute)},
	}
	res, err := MatchTrace(context.Background(), stub, pts)
	if err != nil || res == nil {
		t.Fatalf("got %v %v", res, err)
	}
	route := Route{}
	ApplyMatchResult(&route, res)
	if route.Source != "osrm_match" || route.MatchedDistanceM != 2100 || len(route.MatchedGeometry) != 2 {
		t.Fatalf("route %+v", route)
	}
	geom := GeometryLngLat(res)
	if geom[0][0] != -7.5905 || geom[0][1] != 33.5705 {
		t.Fatalf("lng/lat order %+v", geom[0])
	}
}
