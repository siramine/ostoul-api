package catalog_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/catalog"
)

func TestValidateAlertRuleType_Matrix(t *testing.T) {
	ok := []string{
		"", "overspeed", "idle_timeout", "harsh_braking", "offline",
		"geofence_enter", "geofence_exit", "battery_low", "ext_power_lost", "fuel_sudden_drop",
	}
	for _, rt := range ok {
		if err := catalog.ValidateAlertRuleType(rt); err != nil {
			t.Fatalf("%q: %v", rt, err)
		}
	}
	if err := catalog.ValidateAlertRuleType("geofence"); err == nil {
		t.Fatal("expected reject legacy geofence alias")
	}
	if err := catalog.ValidateAlertRuleType("unknown"); err == nil {
		t.Fatal("expected reject unknown")
	}
}

func TestDefaultAlertRuleThreshold(t *testing.T) {
	if got := catalog.DefaultAlertRuleThreshold("overspeed", 0); got != 120 {
		t.Fatalf("overspeed default=%v", got)
	}
	if got := catalog.DefaultAlertRuleThreshold("battery_low", 0); got != 20 {
		t.Fatalf("battery_low default=%v", got)
	}
	if got := catalog.DefaultAlertRuleThreshold("geofence_enter", 0); got != 0 {
		t.Fatalf("geofence default=%v", got)
	}
	if got := catalog.DefaultAlertRuleThreshold("overspeed", 90); got != 90 {
		t.Fatalf("explicit=%v", got)
	}
}
