package school

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
)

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

func TestEstimateApproach_OSRMDiffersFromHaversine(t *testing.T) {
	now := time.Date(2026, 8, 14, 7, 0, 0, 0, time.UTC)
	// Casa urban leg ~2 km crow-flies.
	lat, lng := 33.5731, -7.5898
	stopLat, stopLng := 33.5892, -7.6100
	speed := 20.0

	havDist, havEta, havSrc := EstimateApproach(context.Background(), nil, lat, lng, stopLat, stopLng, speed, now)
	if havSrc != EtaSourceHaversine {
		t.Fatalf("source=%s", havSrc)
	}
	havDur := havEta.Sub(now)

	osrmDurS := havDur.Seconds() * 2.5
	if osrmDurS < havDur.Seconds()+60 {
		osrmDurS = havDur.Seconds() + 120
	}
	osrmDist := havDist * 1.8

	dist, eta, src := EstimateApproach(context.Background(), &stubRoute{
		enabled: true,
		res:     &routing.RouteResult{DurationS: osrmDurS, DistanceM: osrmDist},
	}, lat, lng, stopLat, stopLng, speed, now)

	if src != EtaSourceOSRM {
		t.Fatalf("source=%s want osrm", src)
	}
	if dist != osrmDist {
		t.Fatalf("dist=%v want %v", dist, osrmDist)
	}
	got := eta.Sub(now)
	if got != time.Duration(osrmDurS*float64(time.Second)) {
		t.Fatalf("eta duration %v want %vs", got, osrmDurS)
	}
	delta := got - havDur
	if delta < time.Minute && delta > -time.Minute {
		t.Fatalf("OSRM ETA should differ measurably from haversine: osrm=%v haversine=%v", got, havDur)
	}
	if dist == havDist {
		t.Fatalf("OSRM distance should differ from haversine: osrm=%v haversine=%v", dist, havDist)
	}
}

func TestEstimateApproach_OSRMDownFallsBack(t *testing.T) {
	now := time.Date(2026, 8, 14, 7, 0, 0, 0, time.UTC)
	lat, lng := 33.5731, -7.5898
	stopLat, stopLng := 33.5892, -7.6100
	speed := 30.0
	wantDist, wantEta, _ := EstimateApproach(context.Background(), nil, lat, lng, stopLat, stopLng, speed, now)

	cases := []struct {
		name   string
		client routing.Client
	}{
		{name: "nil", client: nil},
		{name: "disabled", client: &stubRoute{enabled: false}},
		{name: "no_route", client: &stubRoute{enabled: true, err: routing.ErrNoRoute}},
		{name: "timeout", client: &stubRoute{enabled: true, err: context.DeadlineExceeded}},
		{name: "http_5xx", client: &stubRoute{enabled: true, err: fmt.Errorf("routing: osrm status 503: unavailable")}},
		{name: "other", client: &stubRoute{enabled: true, err: errors.New("dial tcp: connection refused")}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dist, eta, src := EstimateApproach(context.Background(), tc.client, lat, lng, stopLat, stopLng, speed, now)
			if src != EtaSourceHaversine {
				t.Fatalf("source=%s want haversine", src)
			}
			if dist != wantDist {
				t.Fatalf("dist=%v want %v", dist, wantDist)
			}
			if !eta.Equal(wantEta) {
				t.Fatalf("eta=%v want %v", eta, wantEta)
			}
		})
	}
}

func TestEstimateApproach_HTTPServerFallbackNoCrash(t *testing.T) {
	now := time.Date(2026, 8, 14, 7, 0, 0, 0, time.UTC)
	lat, lng := 33.57, -7.59
	stopLat, stopLng := 33.58, -7.58
	speed := 25.0
	wantDist, wantEta, _ := EstimateApproach(context.Background(), nil, lat, lng, stopLat, stopLng, speed, now)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := routing.New(routing.Config{BaseURL: srv.URL, Timeout: time.Second})
	dist, eta, src := EstimateApproach(context.Background(), client, lat, lng, stopLat, stopLng, speed, now)
	if src != EtaSourceHaversine {
		t.Fatalf("source=%s", src)
	}
	if dist != wantDist || !eta.Equal(wantEta) {
		t.Fatalf("dist/eta mismatch: got %v %v want %v %v", dist, eta, wantDist, wantEta)
	}
}
