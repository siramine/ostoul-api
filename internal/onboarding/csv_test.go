package onboarding

import (
	"strings"
	"testing"
)

func TestParseCSVAcceptsVehicleTemplate(t *testing.T) {
	template, ok := CSVTemplate("vehicles")
	if !ok {
		t.Fatal("vehicle template missing")
	}
	rows, errs := ParseCSV("vehicles", strings.NewReader(template+"ABC-123,Model X,,,,,,,,,\n"))
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %#v", errs)
	}
	if len(rows) != 1 || rows[0]["plate"] != "ABC-123" || rows[0]["model"] != "Model X" {
		t.Fatalf("unexpected rows: %#v", rows)
	}
}

func TestParseCSVRejectsMismatchedHeader(t *testing.T) {
	rows, errs := ParseCSV("drivers", strings.NewReader("name,phone\nAlice,123\n"))
	if len(rows) != 0 || len(errs) != 1 || errs[0].Line != 1 {
		t.Fatalf("expected header error, got rows=%#v errors=%#v", rows, errs)
	}
}
