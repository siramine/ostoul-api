package reliability

import (
	"reflect"
	"testing"
	"time"
)

func TestSuggestedActionsOpenTicketAndInstall(t *testing.T) {
	v := VehicleHealth{
		VehicleID:       "veh_1",
		Presence:        "stale",
		DeviceID:        "dev_1",
		Recommendations: []string{"stale_device"},
	}
	tickets := []TicketSummary{{ID: "tkt_1", Subject: "GPS offline", Status: "open", CreatedAt: time.Now()}}
	installs := []InstallSessionSummary{{ID: "ins_1", Status: "in_progress", DeviceID: "dev_1", CreatedAt: time.Now()}}

	got := SuggestedActions(v, tickets, installs)
	want := []OpsAction{
		{Code: ActionViewSupportTicket, Target: "tkt_1"},
		{Code: ActionViewInstallSession, Target: "ins_1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SuggestedActions() = %#v, want %#v", got, want)
	}
}

func TestSuggestedActionsCreateTicketAndInstall(t *testing.T) {
	v := VehicleHealth{
		VehicleID:       "veh_1",
		Presence:        "offline",
		Recommendations: []string{"stale_device", "check_power"},
	}
	got := SuggestedActions(v, nil, nil)
	want := []OpsAction{
		{Code: ActionCreateSupportTicket},
		{Code: ActionCreateInstallSession},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SuggestedActions() = %#v, want %#v", got, want)
	}
}

func TestSuggestedActionsHealthyVehicle(t *testing.T) {
	v := VehicleHealth{VehicleID: "veh_1", Presence: "online", DeviceID: "dev_1"}
	got := SuggestedActions(v, nil, nil)
	if len(got) != 0 {
		t.Fatalf("SuggestedActions() = %#v, want empty", got)
	}
}
