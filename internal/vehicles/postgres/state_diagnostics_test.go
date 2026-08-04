package postgres

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/vehicles"
)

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
