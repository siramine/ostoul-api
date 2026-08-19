package reliability

import (
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/support"
)

func TestSupportTicketDraftStaleOffline(t *testing.T) {
	noPower := false
	v := VehicleHealth{
		VehicleID: "veh_1", Plate: "ABC-123", Presence: "offline", DeviceID: "dev_1",
		Recommendations: []string{"stale_device", "check_power"},
		ExtPower:        &noPower,
		LastPositionAt:  ptrTime(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC)),
	}
	primary := PrimaryRecommendation(v, "")
	if primary != "stale_device" {
		t.Fatalf("primary = %q", primary)
	}
	subject := SupportTicketSubject(v, primary)
	if subject != "ABC-123 — stale_device" {
		t.Fatalf("subject = %q", subject)
	}
	if got := SupportTicketSeverity(v, primary); got != support.SeverityHigh {
		t.Fatalf("severity = %q want high", got)
	}
	desc := SupportTicketDescription(v, primary, "Check fuse box")
	if desc == "" || !containsAll(desc, "Presence: offline", "External power: off", "Operator note", "Check fuse box") {
		t.Fatalf("desc = %q", desc)
	}
}

func TestSupportTicketDraftStalePresence(t *testing.T) {
	v := VehicleHealth{VehicleID: "veh_2", Presence: "stale", Recommendations: []string{"stale_device"}}
	if got := SupportTicketSeverity(v, "stale_device"); got != support.SeverityMedium {
		t.Fatalf("severity = %q", got)
	}
}

func TestSupportTicketDraftRecommendationOverride(t *testing.T) {
	v := VehicleHealth{VehicleID: "veh_3", Plate: "X-9", Presence: "online", Recommendations: []string{"stale_device"}}
	primary := PrimaryRecommendation(v, "check_power")
	if primary != "check_power" {
		t.Fatalf("primary = %q", primary)
	}
	if got := SupportTicketSeverity(v, primary); got != support.SeverityHigh {
		t.Fatalf("severity = %q", got)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
