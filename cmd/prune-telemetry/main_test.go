package main

import (
	"testing"
	"time"
)

func TestTenantPositionRetain_LegalHoldSkips(t *testing.T) {
	days := 30
	retain, skip := tenantPositionRetain(90, &days, true)
	if !skip {
		t.Fatal("legal_hold tenant must be skipped")
	}
	if retain != 0 {
		t.Fatalf("skip retain want 0, got %v", retain)
	}
}

func TestTenantPositionRetain_PerTenantDays(t *testing.T) {
	days := 45
	retain, skip := tenantPositionRetain(90, &days, false)
	if skip {
		t.Fatal("non-hold tenant must not skip")
	}
	if want := 45 * 24 * time.Hour; retain != want {
		t.Fatalf("retain=%v want %v", retain, want)
	}
}

func TestTenantPositionRetain_DefaultDays(t *testing.T) {
	retain, skip := tenantPositionRetain(90, nil, false)
	if skip {
		t.Fatal("unexpected skip")
	}
	if want := 90 * 24 * time.Hour; retain != want {
		t.Fatalf("retain=%v want %v", retain, want)
	}
}
