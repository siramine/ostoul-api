package hardwarelifecycle_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/hardwarelifecycle"
	"github.com/ostoul/ostoul-api/internal/inventory"
)

func TestComputeStagePriority(t *testing.T) {
	base := hardwarelifecycle.StageInput{
		StockStatus:     inventory.StatusInStock,
		DeviceVehicleID: "veh_1",
	}
	if got := hardwarelifecycle.ComputeStage(base); got != hardwarelifecycle.StageActive {
		t.Fatalf("assigned device: got %q", got)
	}
	base.HasActiveInstall = true
	if got := hardwarelifecycle.ComputeStage(base); got != hardwarelifecycle.StageInstalling {
		t.Fatalf("install wins over active: got %q", got)
	}
	base.HasOpenRMA = true
	if got := hardwarelifecycle.ComputeStage(base); got != hardwarelifecycle.StageRMAOpen {
		t.Fatalf("rma wins over install: got %q", got)
	}
	retired := hardwarelifecycle.StageInput{StockStatus: inventory.StatusRetired}
	if got := hardwarelifecycle.ComputeStage(retired); got != hardwarelifecycle.StageRetired {
		t.Fatalf("retired: got %q", got)
	}
}

func TestNormalizeAccessoryType(t *testing.T) {
	got, err := hardwarelifecycle.NormalizeAccessoryType("fuel_probe")
	if err != nil || got != "fuel_probe" {
		t.Fatalf("valid type: %q %v", got, err)
	}
	if _, err := hardwarelifecycle.NormalizeAccessoryType("bogus"); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestNormalizeDays(t *testing.T) {
	if hardwarelifecycle.NormalizeDays(30) != 30 {
		t.Fatal("want 30")
	}
	if hardwarelifecycle.NormalizeDays(7) != 7 {
		t.Fatal("want 7")
	}
	if hardwarelifecycle.NormalizeDays(14) != 7 {
		t.Fatal("default 7")
	}
}
