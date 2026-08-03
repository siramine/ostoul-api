package postgres

import (
	"testing"
	"time"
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
