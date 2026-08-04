package fuelanalytics_test

import (
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
)

func TestCSVTemplate(t *testing.T) {
	tpl := fuelanalytics.CSVTemplate()
	if !strings.HasPrefix(tpl, "date,plate,liters,costMad,odometer,station,cardNumber\n") {
		t.Fatalf("unexpected template header: %q", tpl)
	}
}

func TestParseFuelCSV_DefaultMorocco(t *testing.T) {
	csv := `date,plate,liters,costMad,odometer,station,cardNumber
2026-08-01,12345-A-6,45.5,520.00,125430,Afriquia Casa,CARD-001
02/01/2026, 98ABC 12 ,40,2,450.5,,50000,,
`
	rows, errs := fuelanalytics.ParseFuelCSV(strings.NewReader(csv), nil)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %+v", errs)
	}
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}
	if rows[0].Plate != "12345-A-6" || rows[0].Liters != 45.5 || rows[0].CostMad != 520 {
		t.Fatalf("row0=%+v", rows[0])
	}
	if !strings.Contains(rows[0].Notes, "station:Afriquia Casa") {
		t.Fatalf("notes=%q", rows[0].Notes)
	}
	if rows[1].Plate != "98ABC12" {
		t.Fatalf("plate normalize: %q", rows[1].Plate)
	}
}

func TestParseFuelCSV_FrenchMapping(t *testing.T) {
	colMap := map[string]string{
		"Date":          "date",
		"Immatriculation": "plate",
		"Litres":        "liters",
		"Montant TTC":   "costMad",
		"Kilométrage":   "odometer",
		"Station":       "station",
	}
	csv := "Date,Immatriculation,Litres,Montant TTC,Kilométrage,Station\n" +
		"01/08/2026,12345-A-6,\"45,5\",\"520,00\",100000,Total Casa\n"
	rows, errs := fuelanalytics.ParseFuelCSV(strings.NewReader(csv), colMap)
	if len(errs) != 0 {
		t.Fatalf("errors: %+v", errs)
	}
	if len(rows) != 1 {
		t.Fatalf("want 1 row got %d", len(rows))
	}
	if rows[0].Liters != 45.5 || rows[0].CostMad != 520 {
		t.Fatalf("row=%+v", rows[0])
	}
	if rows[0].LoggedAt.IsZero() {
		t.Fatal("expected parsed date")
	}
}

func TestParseFuelCSV_UnknownPlateStillParsed(t *testing.T) {
	csv := `date,plate,liters,costMad
2026-08-01,MISSING,10,100
badline,,10,100
`
	rows, errs := fuelanalytics.ParseFuelCSV(strings.NewReader(csv), fuelanalytics.DefaultMoroccoColumnMap)
	if len(rows) != 1 {
		t.Fatalf("rows=%d errs=%+v", len(rows), errs)
	}
	if len(errs) != 1 {
		t.Fatalf("want 1 skip error for missing plate, got %+v", errs)
	}
}

func TestNormalizePlate(t *testing.T) {
	if got := fuelanalytics.NormalizePlate("  ab 12-c "); got != "AB12-C" {
		t.Fatalf("got %q", got)
	}
}

func TestValidateColumnMap(t *testing.T) {
	if err := fuelanalytics.ValidateColumnMap(fuelanalytics.DefaultMoroccoColumnMap); err != nil {
		t.Fatal(err)
	}
	if err := fuelanalytics.ValidateColumnMap(map[string]string{"A": "plate"}); err == nil {
		t.Fatal("expected error for missing liters/costMad")
	}
	if err := fuelanalytics.ValidateColumnMap(map[string]string{"A": "nope", "B": "plate", "C": "liters", "D": "costMad"}); err == nil {
		t.Fatal("expected unknown field error")
	}
}
