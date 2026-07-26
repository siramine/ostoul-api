package geofences_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/geofences"
)

func TestContainsCircle(t *testing.T) {
	lat, lng, r := 33.57, -7.58, 500.0
	g := geofences.Geofence{Shape: geofences.ShapeCircle, CenterLat: &lat, CenterLng: &lng, RadiusM: &r}
	if !geofences.Contains(g, 33.5701, -7.5801) {
		t.Fatal("expected inside")
	}
	if geofences.Contains(g, 34.0, -7.0) {
		t.Fatal("expected outside")
	}
}
