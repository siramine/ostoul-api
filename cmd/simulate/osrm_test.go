package main

import (
	"math"
	"testing"
)

func TestStepAlongRoute(t *testing.T) {
	d := &simDevice{Lat: 33.57, Lng: -7.59, Heading: 0}
	d.route = &routePath{
		points: []latLng{
			{33.5700, -7.5900},
			{33.5710, -7.5900},
			{33.5720, -7.5890},
		},
	}
	total := haversineKm(d.route.points[0], d.route.points[1]) +
		haversineKm(d.route.points[1], d.route.points[2])
	if !d.stepAlongRoute(total * 0.4) {
		t.Fatal("expected move")
	}
	if d.route == nil {
		t.Fatal("route should still be active mid-way")
	}
	if math.Abs(d.Lat-33.57) < 1e-6 && math.Abs(d.Lng+7.59) < 1e-6 {
		t.Fatal("position should leave start")
	}
	// Finish the route.
	_ = d.stepAlongRoute(total)
	if d.route != nil {
		t.Fatal("route should clear at end")
	}
}

func TestHaversineCasablancaRabat(t *testing.T) {
	casa := latLng{33.5731, -7.5898}
	rabat := latLng{34.0209, -6.8416}
	km := haversineKm(casa, rabat)
	if km < 70 || km > 110 {
		t.Fatalf("unexpected distance %.1f km", km)
	}
}
