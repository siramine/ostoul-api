package worker

import "testing"

func TestUseDefaultOverspeedFallback(t *testing.T) {
	if !useDefaultOverspeedFallback(0) {
		t.Fatal("expected default when tenant has no rules")
	}
	if useDefaultOverspeedFallback(1) {
		t.Fatal("disabled-only tenants must not get default overspeed")
	}
	if useDefaultOverspeedFallback(3) {
		t.Fatal("configured tenants must not get default overspeed")
	}
}
