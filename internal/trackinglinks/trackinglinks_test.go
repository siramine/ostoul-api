package trackinglinks

import (
	"testing"
	"time"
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
