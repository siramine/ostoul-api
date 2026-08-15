package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/trips"
)

type tripRouteTripsStub struct {
	trip trips.Trip
}

func (s *tripRouteTripsStub) Get(context.Context, string, string) (trips.Trip, error) {
	return s.trip, nil
}
func (s *tripRouteTripsStub) List(context.Context, string) ([]trips.Trip, error) {
	return nil, nil
}

type tripRoutePlayStub struct {
	route trips.Route
}

func (s *tripRoutePlayStub) Route(context.Context, string, trips.Trip) (trips.Route, error) {
	return s.route, nil
}
func (s *tripRoutePlayStub) Series(context.Context, string, trips.Trip) (trips.Series, error) {
	return trips.Series{}, nil
}
func (s *tripRoutePlayStub) Events(context.Context, string, trips.Trip) ([]trips.Event, error) {
	return nil, nil
}
func (s *tripRoutePlayStub) Enrich(context.Context, string, *trips.Trip)      {}
func (s *tripRoutePlayStub) EnrichLight(context.Context, string, *trips.Trip) {}

func authedTripRouteReq(method, path string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	ctx := auth.WithPrincipal(req.Context(), auth.Principal{
		UserID: "u1", TenantID: "t1", Roles: []string{"Admin"},
	})
	return req.WithContext(ctx)
}

func sampleTripRoute() trips.Route {
	t0 := time.Date(2026, 8, 14, 10, 0, 0, 0, time.UTC)
	return trips.Route{
		TripID: "trip_1",
		Points: []trips.RoutePoint{
			{Lat: 33.57, Lng: -7.59, T: t0},
			{Lat: 33.575, Lng: -7.585, T: t0.Add(20 * time.Second)},
			{Lat: 33.58, Lng: -7.58, T: t0.Add(40 * time.Second)},
		},
	}
}

func TestGetTripRoute_MatchedOSRMGeometry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/match/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"matchings":[{
				"confidence":0.9,
				"distance":2100,
				"duration":300,
				"geometry":{"coordinates":[[-7.5905,33.5705],[-7.5855,33.5755],[-7.5805,33.5805]]}
			}]
		}`))
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	raw := sampleTripRoute()
	h := NewHandler(Dependencies{
		Env:      "test",
		Trips:    &tripRouteTripsStub{trip: trips.Trip{ID: "trip_1", TenantID: "t1"}},
		TripPlay: &tripRoutePlayStub{route: raw},
		Routing:  router,
	})
	rec := httptest.NewRecorder()
	h.getTripRoute(rec, authedTripRouteReq(http.MethodGet, "/api/v1/trips/trip_1/route?matched=1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out trips.Route
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "osrm_match" {
		t.Fatalf("source %q", out.Source)
	}
	if len(out.MatchedGeometry) != 3 {
		t.Fatalf("matchedGeometry %+v", out.MatchedGeometry)
	}
	if out.MatchedGeometry[0][0] != -7.5905 || out.MatchedGeometry[0][1] != 33.5705 {
		t.Fatalf("first matched %+v", out.MatchedGeometry[0])
	}
	if out.MatchedDistanceM != 2100 {
		t.Fatalf("matchedDistanceM %v", out.MatchedDistanceM)
	}
	// Raw breadcrumbs always preserved.
	if len(out.Points) != 3 {
		t.Fatalf("raw points %d", len(out.Points))
	}
}

func TestGetTripRoute_PrefersStoredMatch(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":"Ok","matchings":[]}`))
	}))
	defer srv.Close()

	km := 4.2
	stored := trips.Trip{
		ID: "trip_1", TenantID: "t1",
		MatchedDistanceKm: &km,
		MatchedGeometry:   [][]float64{{-7.59, 33.57}, {-7.58, 33.58}, {-7.57, 33.59}},
	}
	h := NewHandler(Dependencies{
		Env:      "test",
		Trips:    &tripRouteTripsStub{trip: stored},
		TripPlay: &tripRoutePlayStub{route: sampleTripRoute()},
		Routing:  routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second}),
	})
	rec := httptest.NewRecorder()
	h.getTripRoute(rec, authedTripRouteReq(http.MethodGet, "/api/v1/trips/trip_1/route?matched=1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if called {
		t.Fatal("OSRM must not be called when stored match present")
	}
	var out trips.Route
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "osrm_match" {
		t.Fatalf("source %q", out.Source)
	}
	if out.MatchedDistanceM != 4200 {
		t.Fatalf("matchedDistanceM %v", out.MatchedDistanceM)
	}
	if len(out.MatchedGeometry) != 3 || out.MatchedGeometry[2][0] != -7.57 {
		t.Fatalf("geom %+v", out.MatchedGeometry)
	}
	if len(out.Points) != 3 {
		t.Fatalf("raw points must remain, got %d", len(out.Points))
	}
}

func TestGetTripRoute_OSRMOffKeepsRaw(t *testing.T) {
	raw := sampleTripRoute()
	h := NewHandler(Dependencies{
		Env:      "test",
		Trips:    &tripRouteTripsStub{trip: trips.Trip{ID: "trip_1", TenantID: "t1"}},
		TripPlay: &tripRoutePlayStub{route: raw},
		Routing:  nil,
	})
	rec := httptest.NewRecorder()
	h.getTripRoute(rec, authedTripRouteReq(http.MethodGet, "/api/v1/trips/trip_1/route?matched=1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out trips.Route
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "" || len(out.MatchedGeometry) != 0 {
		t.Fatalf("want raw-only when OSRM off, got source=%q matched=%v", out.Source, out.MatchedGeometry)
	}
	if len(out.Points) != 3 {
		t.Fatalf("want raw points preserved, got %d", len(out.Points))
	}
}

func TestGetTripRoute_OSRMDownKeepsRaw(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	raw := sampleTripRoute()
	h := NewHandler(Dependencies{
		Env:      "test",
		Trips:    &tripRouteTripsStub{trip: trips.Trip{ID: "trip_1", TenantID: "t1"}},
		TripPlay: &tripRoutePlayStub{route: raw},
		Routing:  router,
	})
	rec := httptest.NewRecorder()
	h.getTripRoute(rec, authedTripRouteReq(http.MethodGet, "/api/v1/trips/trip_1/route?matched=1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out trips.Route
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "" || len(out.MatchedGeometry) != 0 {
		t.Fatalf("want raw-only, got source=%q matched=%v", out.Source, out.MatchedGeometry)
	}
	if len(out.Points) != 3 {
		t.Fatalf("want raw points preserved, got %d", len(out.Points))
	}
	if out.Points[0].Lat != 33.57 || out.Points[0].Lng != -7.59 {
		t.Fatalf("raw point %+v", out.Points[0])
	}
}

func TestGetTripRoute_WithoutMatchedQuerySkipsOSRM(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":"Ok","matchings":[]}`))
	}))
	defer srv.Close()

	router := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	h := NewHandler(Dependencies{
		Env:      "test",
		Trips:    &tripRouteTripsStub{trip: trips.Trip{ID: "trip_1", TenantID: "t1"}},
		TripPlay: &tripRoutePlayStub{route: sampleTripRoute()},
		Routing:  router,
	})
	rec := httptest.NewRecorder()
	h.getTripRoute(rec, authedTripRouteReq(http.MethodGet, "/api/v1/trips/trip_1/route"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if called {
		t.Fatal("OSRM should not be called without matched=1")
	}
	var out trips.Route
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Source != "" || len(out.MatchedGeometry) != 0 {
		t.Fatalf("unexpected match fields %+v", out)
	}
}
