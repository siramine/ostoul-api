package geo

import "testing"

func TestDistanceToPolylineM(t *testing.T) {
	// Short segment in Casablanca area
	pts := []Point{
		{Lat: 33.5731, Lng: -7.5898},
		{Lat: 33.5800, Lng: -7.5800},
	}
	// Midpoint-ish should be near the segment
	midLat := (pts[0].Lat + pts[1].Lat) / 2
	midLng := (pts[0].Lng + pts[1].Lng) / 2
	d := DistanceToPolylineM(midLat, midLng, pts)
	if d > 50 {
		t.Fatalf("expected near corridor, got %.1f m", d)
	}
	// Far point (Rabat-ish)
	far := DistanceToPolylineM(34.0209, -6.8416, pts)
	if far < 1000 {
		t.Fatalf("expected far from corridor, got %.1f m", far)
	}
	if DistanceToPolylineM(0, 0, nil) == 0 {
		t.Fatal("empty polyline should be Inf")
	}
}
