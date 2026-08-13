package postgres

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/vehicles"
)

func ptrBool(v bool) *bool       { return &v }
func ptrFloat(v float64) *float64 { return &v }
func ptrInt(v int) *int         { return &v }

func TestDiagnosticValuesExtractCommonKeys(t *testing.T) {
	at := time.Now().UTC()
	ext, battery, signal, satellites, accuracy, updated := diagnosticValues(map[string]any{
		"ext_power":      false,
		"battery_pct":    85.0,
		"gsm_signal":     3.0,
		"satellites":     9.0,
		"gps_accuracy_m": 4.5,
	}, at)
	if ext == nil || *ext || battery == nil || *battery != 85 || signal == nil || *signal != 3 ||
		satellites == nil || *satellites != 9 || accuracy == nil || *accuracy != 4.5 || updated == nil {
		t.Fatalf("unexpected diagnostics: %#v %#v %#v %#v %#v %#v", ext, battery, signal, satellites, accuracy, updated)
	}
}

func TestDiagnosticValuesGoldenModels(t *testing.T) {
	at := time.Now().UTC()
	cases := []struct {
		name       string
		attrs      map[string]any
		ext        *bool
		battery    *float64
		gsm        *float64
		sats       *int
		accuracy   *float64
		wantUpdated bool
	}{
		{
			name: "Teltonika FMC130 / FMB140 Traccar canonical",
			attrs: map[string]any{
				"batteryLevel": 87.0,
				"rssi":         4.0,
				"power":        12.6,
				"sat":          11.0,
				"accuracy":     3.2,
				"ignition":     true,
			},
			ext: ptrBool(true), battery: ptrFloat(87), gsm: ptrFloat(4), sats: ptrInt(11), accuracy: ptrFloat(3.2),
			wantUpdated: true,
		},
		{
			name: "Teltonika FMB920 raw io aliases",
			attrs: map[string]any{
				"io113": 72.0, // battery level %
				"io21":  3.0,  // GSM 0–5
				"io66":  13.1, // external voltage
				"sat":   8.0,
			},
			ext: ptrBool(true), battery: ptrFloat(72), gsm: ptrFloat(3), sats: ptrInt(8),
			wantUpdated: true,
		},
		{
			name: "Teltonika power cut (near-zero external voltage)",
			attrs: map[string]any{
				"batteryLevel": 41.0,
				"power":        0.0,
				"rssi":         2.0,
				"sat":          6.0,
			},
			ext: ptrBool(false), battery: ptrFloat(41), gsm: ptrFloat(2), sats: ptrInt(6),
			wantUpdated: true,
		},
		{
			name: "Queclink GL300 portable",
			attrs: map[string]any{
				"batteryLevel": 55.0,
				"charge":       true,
				"rssi":         19.0,
				"sat":          9.0,
			},
			ext: ptrBool(true), battery: ptrFloat(55), gsm: ptrFloat(19), sats: ptrInt(9),
			wantUpdated: true,
		},
		{
			name: "Concox GT06 / Jimi gt06 family",
			attrs: map[string]any{
				"batteryLevel": 90.0,
				"rssi":         4.0,
				"sat":          7.0,
				"charge":       false,
			},
			ext: ptrBool(false), battery: ptrFloat(90), gsm: ptrFloat(4), sats: ptrInt(7),
			wantUpdated: true,
		},
		{
			name: "OsmAnd / Traccar Client",
			attrs: map[string]any{
				"batteryLevel": 80.0,
				"charge":       true,
				"sat":          12.0,
				"accuracy":     8.0,
			},
			ext: ptrBool(true), battery: ptrFloat(80), sats: ptrInt(12), accuracy: ptrFloat(8),
			wantUpdated: true,
		},
		{
			name: "voltage-only battery must not become percent",
			attrs: map[string]any{
				"battery": 3.9, // Traccar KEY_BATTERY volts
				"power":   12.1,
			},
			ext: ptrBool(true),
			wantUpdated: true,
		},
		{
			name:        "empty attrs",
			attrs:       map[string]any{},
			wantUpdated: false,
		},
		{
			name:        "nil attrs",
			attrs:       nil,
			wantUpdated: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ext, battery, gsm, sats, accuracy, updated := diagnosticValues(tc.attrs, at)
			assertOptBool(t, "extPower", ext, tc.ext)
			assertOptFloat(t, "batteryPct", battery, tc.battery)
			assertOptFloat(t, "gsmSignal", gsm, tc.gsm)
			assertOptInt(t, "satellites", sats, tc.sats)
			assertOptFloat(t, "gpsAccuracy", accuracy, tc.accuracy)
			if tc.wantUpdated {
				if updated == nil {
					t.Fatalf("expected diag_updated_at")
				}
			} else if updated != nil {
				t.Fatalf("unexpected diag_updated_at")
			}
		})
	}
}

func assertOptBool(t *testing.T, label string, got, want *bool) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("%s: got %#v want nil", label, got)
		}
		return
	}
	if got == nil || *got != *want {
		t.Fatalf("%s: got %#v want %v", label, got, *want)
	}
}

func assertOptFloat(t *testing.T, label string, got, want *float64) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("%s: got %#v want nil", label, got)
		}
		return
	}
	if got == nil || *got != *want {
		t.Fatalf("%s: got %#v want %v", label, got, *want)
	}
}

func assertOptInt(t *testing.T, label string, got, want *int) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("%s: got %#v want nil", label, got)
		}
		return
	}
	if got == nil || *got != *want {
		t.Fatalf("%s: got %#v want %v", label, got, *want)
	}
}

func TestPresenceDiagnosticKind(t *testing.T) {
	cases := []struct {
		presence vehicles.Presence
		kind     string
	}{
		{vehicles.PresenceOnline, "presence_online"},
		{vehicles.PresenceOffline, "presence_offline"},
		{vehicles.PresenceStale, "presence_stale"},
		{"", ""},
	}
	for _, tc := range cases {
		kind, summary := presenceDiagnosticKind(tc.presence)
		if kind != tc.kind {
			t.Fatalf("presence %q: kind %q want %q", tc.presence, kind, tc.kind)
		}
		if tc.kind != "" && summary == "" {
			t.Fatalf("presence %q: empty summary", tc.presence)
		}
	}
}
