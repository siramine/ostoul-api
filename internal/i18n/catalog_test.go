package i18n

import (
	"strings"
	"testing"
)

func TestReportActionFR(t *testing.T) {
	got := ReportAction("fr", "3 vehicles are stale or offline")
	if !strings.Contains(got, "véhicules sont périmés") {
		t.Fatalf("got %q", got)
	}
	if ReportAction("en", "3 vehicles are stale or offline") != "3 vehicles are stale or offline" {
		t.Fatal("en should pass through")
	}
	if ReportAction("fr", "No critical actions — fleet looks healthy") != "Aucune action critique — la flotte semble en bon état" {
		t.Fatal("healthy line")
	}
}
