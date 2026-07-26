package geo

import "testing"

func TestHaversineKm(t *testing.T) {
	// Casablanca → Rabat ≈ 85–90 km
	km := HaversineKm(33.5731, -7.5898, 34.0209, -6.8416)
	if km < 80 || km > 100 {
		t.Fatalf("unexpected distance: %v", km)
	}
	if HaversineM(33.5731, -7.5898, 33.5731, -7.5898) != 0 {
		t.Fatal("same point should be 0")
	}
}
