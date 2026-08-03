package postgres

import (
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/reports"
)

func TestRenderExecutiveFrenchLocalizesActionLines(t *testing.T) {
	_, body := renderExecutive("fr", reports.Snapshot{
		TenantName:    "Demo",
		ActionSummary: []string{"2 vehicles are stale or offline"},
	})
	if !strings.Contains(body, "véhicules sont périmés ou hors ligne") {
		t.Fatalf("French action line was not localized: %s", body)
	}
	if strings.Contains(body, "vehicles are stale or offline") {
		t.Fatalf("English action line remains in French report: %s", body)
	}
}
