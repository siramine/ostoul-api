package reliability

import (
	"reflect"
	"testing"
)

func TestRecommendationCodes(t *testing.T) {
	noPower := false
	noSignal := 0.0
	got := RecommendationCodes(VehicleHealth{
		Presence: "stale", DeviceID: "dev_1", ExtPower: &noPower, GsmSignal: &noSignal,
	})
	want := []string{"stale_device", "check_power", "await_signal"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RecommendationCodes() = %#v, want %#v", got, want)
	}
}

func TestRecommendationCodesWithoutDevice(t *testing.T) {
	got := RecommendationCodes(VehicleHealth{})
	if !reflect.DeepEqual(got, []string{"stale_device"}) {
		t.Fatalf("RecommendationCodes() = %#v", got)
	}
}
