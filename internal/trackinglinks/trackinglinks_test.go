package trackinglinks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
)

func TestSnapCoordinate(t *testing.T) {
	lat, lng := SnapCoordinate(33.573110, -7.589843, 200)
	lat2, lng2 := SnapCoordinate(33.573150, -7.589800, 200)
	if lat != lat2 || lng != lng2 {
		t.Fatalf("expected same grid cell got (%v,%v) vs (%v,%v)", lat, lng, lat2, lng2)
	}
	lat3, lng3 := SnapCoordinate(34.5, -8.5, 200)
	if lat3 == lat && lng3 == lng {
		t.Fatal("distant points should snap differently")
	}
}

func TestSnapGeometry(t *testing.T) {
	// Nearby points collapse to one cell; distant point keeps a second vertex.
	in := [][]float64{
		{-7.589843, 33.573110},
		{-7.589800, 33.573150},
		{-7.60, 33.58},
	}
	out := SnapGeometry(in, 200)
	if len(out) < 2 {
		t.Fatalf("want >=2 after snap, got %v", out)
	}
	if out[0][0] == out[1][0] && out[0][1] == out[1][1] {
		t.Fatal("consecutive duplicates should be removed")
	}
	if SnapGeometry([][]float64{{-7.59, 33.57}}, 200) != nil {
		t.Fatal("single point → nil")
	}
	if SnapGeometry(nil, 200) != nil {
		t.Fatal("empty → nil")
	}
}

func TestBuildPublicRouteGeometry(t *testing.T) {
	ctx := context.Background()
	if geom := BuildPublicRouteGeometry(ctx, nil, 200, []routing.LatLng{{33.57, -7.59}, {33.58, -7.58}}); geom != nil {
		t.Fatal("disabled client → nil")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":"Ok",
			"routes":[{
				"distance":1200,"duration":180,
				"geometry":{"coordinates":[[-7.5901,33.5701],[-7.5851,33.5751],[-7.5801,33.5801]]},
				"legs":[{"distance":1200,"duration":180}]
			}]
		}`))
	}))
	defer srv.Close()

	client := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	geom := BuildPublicRouteGeometry(ctx, client, 50, []routing.LatLng{
		{Lat: 33.57, Lng: -7.59},
		{Lat: 33.58, Lng: -7.58},
	})
	if len(geom) < 2 {
		t.Fatalf("geom %v", geom)
	}
	// lng,lat order preserved after snap.
	if geom[0][0] > 0 || geom[0][1] < 30 {
		t.Fatalf("expected Morocco-ish lng/lat, got %v", geom[0])
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer down.Close()
	bad := routing.New(routing.Config{BaseURL: down.URL, Timeout: time.Second})
	if g := BuildPublicRouteGeometry(ctx, bad, 200, []routing.LatLng{{33.57, -7.59}, {33.58, -7.58}}); g != nil {
		t.Fatalf("OSRM down → nil, got %v", g)
	}
}

func TestHashTokenStable(t *testing.T) {
	a := HashToken("abc")
	b := HashToken("abc")
	if a != b || a == "" {
		t.Fatalf("hash unstable %q %q", a, b)
	}
	if HashToken("abd") == a {
		t.Fatal("different tokens must differ")
	}
}

func TestNormalizeCreate(t *testing.T) {
	in := NormalizeCreate(CreateInput{}, testingNow())
	if in.VisibilityHours != DefaultVisibilityHours {
		t.Fatalf("hours %d", in.VisibilityHours)
	}
	if in.LocationPrecisionM != DefaultPrecisionM {
		t.Fatalf("precision %d", in.LocationPrecisionM)
	}
	if in.ExpiresAt == nil {
		t.Fatal("expires required")
	}
}

func testingNow() time.Time {
	return time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
}
