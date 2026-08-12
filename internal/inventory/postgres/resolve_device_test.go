package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/ostoul/ostoul-api/internal/app/memory"
	"github.com/ostoul/ostoul-api/internal/inventory"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func TestResolveItemDeviceID_FindOrProvision(t *testing.T) {
	devs := memory.NewDeviceService()
	svc := &Service{Devices: devs}
	ctx := context.Background()
	tid := "org_test"

	existing, err := devs.Provision(ctx, tid, "356938035643801", "SN-EXIST", "FMC130")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("link explicit deviceId", func(t *testing.T) {
		id, err := svc.resolveItemDeviceID(ctx, tid, inventory.CreateItemInput{
			DeviceID: existing.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if id != existing.ID {
			t.Fatalf("got %s want %s", id, existing.ID)
		}
	})

	t.Run("find by imei", func(t *testing.T) {
		id, err := svc.resolveItemDeviceID(ctx, tid, inventory.CreateItemInput{
			IMEI:   "356938035643801",
			Serial: "SN-OTHER",
			Model:  "FMC130",
		})
		if err != nil {
			t.Fatal(err)
		}
		if id != existing.ID {
			t.Fatalf("got %s want existing %s", id, existing.ID)
		}
	})

	t.Run("provision when missing", func(t *testing.T) {
		id, err := svc.resolveItemDeviceID(ctx, tid, inventory.CreateItemInput{
			IMEI:   "356938035643802",
			Serial: "SN-NEW",
			Model:  "FMB920",
		})
		if err != nil {
			t.Fatal(err)
		}
		d, err := devs.Get(ctx, tid, id)
		if err != nil {
			t.Fatal(err)
		}
		if d.IMEI != "356938035643802" || d.Serial != "SN-NEW" {
			t.Fatalf("unexpected device %+v", d)
		}
	})

	t.Run("require imei when no deviceId", func(t *testing.T) {
		_, err := svc.resolveItemDeviceID(ctx, tid, inventory.CreateItemInput{
			Serial: "SN-X",
			Model:  "FMC130",
		})
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed {
			t.Fatalf("want validation, got %v", err)
		}
	})
}
