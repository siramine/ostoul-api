package portal_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/portal"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
)

func TestApplyToCreate(t *testing.T) {
	s := portal.Settings{
		VisibilityHours:    48,
		LocationPrecisionM: 100,
		ShowPOD:            false,
		ShowVehicleApprox:  true,
	}
	in := portal.ApplyToCreate(trackinglinks.CreateInput{}, s)
	if in.VisibilityHours != 48 || in.LocationPrecisionM != 100 {
		t.Fatalf("hours/precision: %+v", in)
	}
	if in.ShowPOD == nil || *in.ShowPOD {
		t.Fatalf("showPod want false")
	}
	trueVal := true
	in2 := portal.ApplyToCreate(trackinglinks.CreateInput{VisibilityHours: 12, ShowPOD: &trueVal}, s)
	if in2.VisibilityHours != 12 || in2.ShowPOD == nil || !*in2.ShowPOD {
		t.Fatalf("override: %+v", in2)
	}
}

func TestNormalizeLocale(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"en", "en"}, {"FR", "fr"}, {"ar", "ar"}, {"", "en"},
	} {
		got, err := portal.NormalizeLocale(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("%q -> %q %v", tc.in, got, err)
		}
	}
	if _, err := portal.NormalizeLocale("de"); err == nil {
		t.Fatal("expected validation")
	}
}
