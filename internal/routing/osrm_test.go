package routing

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewDisabled(t *testing.T) {
	if New(Config{}) != nil {
		t.Fatal("empty URL should return nil")
	}
	if New(Config{BaseURL: "  "}) != nil {
		t.Fatal("whitespace URL should return nil")
	}
	if Enabled(nil) {
		t.Fatal("nil client not enabled")
	}
}

func TestRouteOk(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/driving/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"routes":[{
				"distance":1200.5,
				"duration":180.25,
				"geometry":{"coordinates":[[-7.59,33.57],[-7.58,33.58]]},
				"legs":[{"distance":1200.5,"duration":180.25}]
			}]
		}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	res, err := c.Route(context.Background(), "", []LatLng{{33.57, -7.59}, {33.58, -7.58}}, RouteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if res.DistanceM != 1200.5 || res.DurationS != 180.25 {
		t.Fatalf("got dist=%v dur=%v", res.DistanceM, res.DurationS)
	}
	if len(res.Geometry) != 2 {
		t.Fatalf("geometry len %d", len(res.Geometry))
	}
	if res.Geometry[0].Lat != 33.57 || res.Geometry[0].Lng != -7.59 {
		t.Fatalf("first point %+v", res.Geometry[0])
	}
	if len(res.Legs) != 1 || res.Legs[0].DurationS != 180.25 {
		t.Fatalf("legs %+v", res.Legs)
	}
}

func TestRouteNoRoute(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"NoRoute","routes":[]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	_, err := c.Route(context.Background(), "driving", []LatLng{{0, 0}, {1, 1}}, RouteOpts{Overview: "false"})
	if !errors.Is(err, ErrNoRoute) {
		t.Fatalf("want ErrNoRoute, got %v", err)
	}
}

func TestRouteHTTP503(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	_, err := c.Route(context.Background(), "driving", []LatLng{{33.57, -7.59}, {33.58, -7.58}}, RouteOpts{})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Fatalf("want 503 in error, got %v", err)
	}
}

func TestRouteTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":"Ok","routes":[]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: 50 * time.Millisecond})
	_, err := c.Route(context.Background(), "driving", []LatLng{{33.57, -7.59}, {33.58, -7.58}}, RouteOpts{})
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/nearest/v1/driving/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":"Ok","waypoints":[]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	if !c.Healthy(context.Background()) {
		t.Fatal("expected healthy")
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer down.Close()
	c2 := New(Config{BaseURL: down.URL, Timeout: time.Second})
	if c2.Healthy(context.Background()) {
		t.Fatal("5xx should be unhealthy")
	}
}

func TestRouteNilClient(t *testing.T) {
	var c *OSRM
	_, err := c.Route(context.Background(), "", []LatLng{{1, 2}, {3, 4}}, RouteOpts{})
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("got %v", err)
	}
	if c.Healthy(context.Background()) {
		t.Fatal("nil should not be healthy")
	}
	_, err = c.Match(context.Background(), "", []LatLng{{1, 2}, {3, 4}}, MatchOpts{})
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("match got %v", err)
	}
}

func TestMatchOk(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/match/v1/driving/") {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.URL.Query().Get("geometries") != "geojson" {
			t.Errorf("geometries %s", r.URL.Query().Get("geometries"))
		}
		// Semicolon-delimited OSRM timestamps; use RawQuery (Query() splits on ';').
		if !strings.Contains(r.URL.RawQuery, "timestamps=") {
			t.Errorf("expected timestamps in %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"matchings":[{
				"confidence":0.92,
				"distance":980.5,
				"duration":140,
				"geometry":{"coordinates":[[-7.5901,33.5701],[-7.5802,33.5802]]}
			}]
		}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	t0 := time.Unix(1_700_000_000, 0).UTC()
	t1 := t0.Add(30 * time.Second)
	res, err := c.Match(context.Background(), "", []LatLng{{33.57, -7.59}, {33.58, -7.58}}, MatchOpts{
		Timestamps: []time.Time{t0, t1},
		Tidy:       true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.DistanceM != 980.5 || res.DurationS != 140 {
		t.Fatalf("got dist=%v dur=%v", res.DistanceM, res.DurationS)
	}
	if len(res.Geometry) != 2 {
		t.Fatalf("geometry len %d", len(res.Geometry))
	}
	if res.Geometry[0].Lat != 33.5701 || res.Geometry[0].Lng != -7.5901 {
		t.Fatalf("first %+v", res.Geometry[0])
	}
	if res.Confidence < 0.9 {
		t.Fatalf("confidence %v", res.Confidence)
	}
}

func TestMatchNoMatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"NoMatch","matchings":[]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	_, err := c.Match(context.Background(), "driving", []LatLng{{0, 0}, {1, 1}}, MatchOpts{})
	if !errors.Is(err, ErrNoMatch) {
		t.Fatalf("want ErrNoMatch, got %v", err)
	}
}

func TestMatchHTTP503(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	_, err := c.Match(context.Background(), "driving", []LatLng{{33.57, -7.59}, {33.58, -7.58}}, MatchOpts{})
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("want 503, got %v", err)
	}
}

func TestTableOk(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/table/v1/driving/") {
			t.Errorf("path %s", r.URL.Path)
		}
		if !strings.Contains(r.URL.RawQuery, "annotations=duration,distance") {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"durations":[[0,10.5],[12,0]],
			"distances":[[0,100],[120,0]]
		}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	res, err := c.Table(context.Background(), "", []LatLng{{33.57, -7.59}, {33.58, -7.58}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Durations[0][1] != 10.5 || res.Distances[1][0] != 120 {
		t.Fatalf("got %+v", res)
	}
}

func TestTableNilDurationCell(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"Ok","durations":[[0,null],[1,0]],"distances":[[0,null],[10,0]]}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Timeout: time.Second})
	res, err := c.Table(context.Background(), "driving", []LatLng{{1, 2}, {3, 4}})
	if err != nil {
		t.Fatal(err)
	}
	if !math.IsInf(res.Durations[0][1], 1) {
		t.Fatalf("want Inf, got %v", res.Durations[0][1])
	}
}
