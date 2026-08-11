package immobilize_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/immobilize"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func TestCheckSpeedGate(t *testing.T) {
	if err := immobilize.CheckSpeedGate(0); err != nil {
		t.Fatalf("stationary: %v", err)
	}
	if err := immobilize.CheckSpeedGate(-0.1); err != nil {
		t.Fatalf("negative treated as not moving: %v", err)
	}
	err := immobilize.CheckSpeedGate(0.1)
	if err == nil {
		t.Fatal("expected unsafe_to_immobilize")
	}
	ae, ok := err.(*apperr.Error)
	if !ok || ae.Code != apperr.CodeConflict {
		t.Fatalf("want conflict, got %#v", err)
	}
	if ae.Meta["reason"] != immobilize.ReasonUnsafeToImmobilize {
		t.Fatalf("meta: %#v", ae.Meta)
	}
	if ae.Meta["speedKmh"] != "0.1" {
		t.Fatalf("speed meta: %q", ae.Meta["speedKmh"])
	}
}

func TestCheckDeviceCapability(t *testing.T) {
	if err := immobilize.CheckDeviceCapability(true); err != nil {
		t.Fatal(err)
	}
	err := immobilize.CheckDeviceCapability(false)
	if err == nil {
		t.Fatal("expected device_not_capable")
	}
	ae := err.(*apperr.Error)
	if ae.Meta["reason"] != immobilize.ReasonDeviceNotCapable {
		t.Fatalf("meta: %#v", ae.Meta)
	}
}

func TestStatusGuards(t *testing.T) {
	if !immobilize.CanApprove(immobilize.StatusPendingApproval) {
		t.Fatal("approve pending")
	}
	if immobilize.CanApprove(immobilize.StatusApproved) {
		t.Fatal("no re-approve")
	}
	if !immobilize.CanReject(immobilize.StatusPendingApproval) {
		t.Fatal("reject pending")
	}
	if !immobilize.CanRestore(immobilize.StatusAcked) {
		t.Fatal("restore acked")
	}
	if immobilize.CanRestore(immobilize.StatusPendingApproval) {
		t.Fatal("no restore pending")
	}
	if immobilize.CanRestore(immobilize.StatusRejected) {
		t.Fatal("no restore rejected")
	}
	if immobilize.CanRestore(immobilize.StatusRestorePending) {
		t.Fatal("no re-restore while pending")
	}
	if !immobilize.CanAck(immobilize.StatusApproved) {
		t.Fatal("ack approved")
	}
	if !immobilize.CanFail(immobilize.StatusRestorePending) {
		t.Fatal("fail restore_pending")
	}
	if !immobilize.CanCompleteRestore(immobilize.StatusRestorePending) {
		t.Fatal("complete restore")
	}
}
