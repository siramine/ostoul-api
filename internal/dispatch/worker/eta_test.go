package worker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/routing"
)

// stubRoute is a programmable routing.Client for ETA tests.
type stubRoute struct {
	enabled bool
	res     *routing.RouteResult
	err     error
	calls   int
}

func (s *stubRoute) Enabled() bool { return s.enabled }

func (s *stubRoute) Route(context.Context, string, []routing.LatLng, routing.RouteOpts) (*routing.RouteResult, error) {
	s.calls++
	return s.res, s.err
}

func (s *stubRoute) Healthy(context.Context) bool { return s.enabled && s.err == nil }

func (s *stubRoute) Match(context.Context, string, []routing.LatLng, routing.MatchOpts) (*routing.MatchResult, error) {
	return nil, routing.ErrDisabled
}

func (s *stubRoute) Table(context.Context, string, []routing.LatLng) (*routing.TableResult, error) {
	return nil, routing.ErrDisabled
}

func TestComputeStopETA_OSRMDiffersFromHaversine(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	// Casa-ish urban leg: ~2 km crow-flies → haversine at 25 km/h ≈ 4.8 min.
	lat, lng := 33.5731, -7.5898
	stopLat, stopLng := 33.5892, -7.6100
	speed := 25.0

	hav := haversineETA(lat, lng, stopLat, stopLng, speed, now)
	havDur := hav.Sub(now)

	// OSRM returns a much longer road duration (one-way streets / detour).
	osrmDurS := havDur.Seconds() * 2.5
	if osrmDurS < havDur.Seconds()+60 {
		osrmDurS = havDur.Seconds() + 120 // ensure ≥1 min difference
	}

	metrics := observ.NewRegistry("test")
	w := &ETAWorker{
		Routing: &stubRoute{
			enabled: true,
			res:     &routing.RouteResult{DurationS: osrmDurS, DistanceM: 5000},
		},
		Metrics: metrics,
	}

	eta, source := w.computeStopETA(context.Background(), lat, lng, speed, stopLat, stopLng, now)
	if source != etaSourceOSRM {
		t.Fatalf("source=%s want osrm", source)
	}
	got := eta.Sub(now)
	if got != time.Duration(osrmDurS*float64(time.Second)) {
		t.Fatalf("eta duration %v want %vs", got, osrmDurS)
	}
	delta := got - havDur
	if delta < time.Minute && delta > -time.Minute {
		t.Fatalf("OSRM ETA should differ measurably from haversine: osrm=%v haversine=%v", got, havDur)
	}
}

func TestComputeStopETA_OSRMDownFallsBack(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	lat, lng := 33.5731, -7.5898
	stopLat, stopLng := 33.5892, -7.6100
	speed := 40.0
	want := haversineETA(lat, lng, stopLat, stopLng, speed, now)

	cases := []struct {
		name   string
		client routing.Client
		reason string
	}{
		{name: "nil", client: nil, reason: "disabled"},
		{name: "disabled", client: &stubRoute{enabled: false}, reason: "disabled"},
		{name: "no_route", client: &stubRoute{enabled: true, err: routing.ErrNoRoute}, reason: "no_route"},
		{name: "timeout", client: &stubRoute{enabled: true, err: context.DeadlineExceeded}, reason: "timeout"},
		{name: "http_5xx", client: &stubRoute{enabled: true, err: fmt.Errorf("routing: osrm status 503: unavailable")}, reason: "http_5xx"},
		{name: "other", client: &stubRoute{enabled: true, err: errors.New("dial tcp: connection refused")}, reason: "error"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metrics := observ.NewRegistry("test")
			w := &ETAWorker{Routing: tc.client, Metrics: metrics}
			eta, source := w.computeStopETA(context.Background(), lat, lng, speed, stopLat, stopLng, now)
			if source != etaSourceHaversine {
				t.Fatalf("source=%s want haversine", source)
			}
			if !eta.Equal(want) {
				t.Fatalf("eta=%v want haversine %v", eta, want)
			}
		})
	}
}

func TestComputeStopETA_HTTPServerFallbackNoCrash(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	lat, lng := 33.57, -7.59
	stopLat, stopLng := 33.58, -7.58
	speed := 30.0
	want := haversineETA(lat, lng, stopLat, stopLng, speed, now)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	w := &ETAWorker{Routing: c}
	eta, source := w.computeStopETA(context.Background(), lat, lng, speed, stopLat, stopLng, now)
	if source != etaSourceHaversine {
		t.Fatalf("source=%s", source)
	}
	if !eta.Equal(want) {
		t.Fatalf("eta=%v want %v", eta, want)
	}
}

func TestComputeStopETA_OSRMHTTPOk(t *testing.T) {
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	lat, lng := 33.57, -7.59
	stopLat, stopLng := 33.58, -7.58
	speed := 30.0
	hav := haversineETA(lat, lng, stopLat, stopLng, speed, now)

	const roadDurS = 900.0 // 15 min — longer than short haversine leg
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/route/v1/") {
			t.Errorf("path %s", r.URL.Path)
		}
		if !strings.Contains(r.URL.RawQuery, "overview=false") {
			t.Errorf("expected overview=false, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fmt.Sprintf(`{
			"code":"Ok",
			"routes":[{"distance":4500,"duration":%g,"geometry":{"coordinates":[]},"legs":[]}]
		}`, roadDurS)))
	}))
	defer srv.Close()

	c := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	w := &ETAWorker{Routing: c}
	eta, source := w.computeStopETA(context.Background(), lat, lng, speed, stopLat, stopLng, now)
	if source != etaSourceOSRM {
		t.Fatalf("source=%s want osrm", source)
	}
	got := eta.Sub(now)
	if got != 900*time.Second {
		t.Fatalf("got %v want 900s", got)
	}
	if got == hav.Sub(now) {
		t.Fatal("OSRM ETA should not equal haversine for this fixture")
	}
}

func TestFallbackReason(t *testing.T) {
	if got := fallbackReason(routing.ErrNoRoute); got != "no_route" {
		t.Fatalf("got %s", got)
	}
	if got := fallbackReason(routing.ErrDisabled); got != "disabled" {
		t.Fatalf("got %s", got)
	}
	if got := fallbackReason(context.DeadlineExceeded); got != "timeout" {
		t.Fatalf("got %s", got)
	}
}
