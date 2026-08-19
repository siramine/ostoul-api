package reliability

import (
	"fmt"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/support"
	"github.com/ostoul/ostoul-api/internal/vehicles"
)

// CreateSupportTicketInput is the optional body for POST .../support-ticket.
type CreateSupportTicketInput struct {
	Recommendation string `json:"recommendation"`
	Note           string `json:"note"`
}

// PrimaryRecommendation picks the recommendation code driving subject/severity.
func PrimaryRecommendation(v VehicleHealth, override string) string {
	if rec := strings.TrimSpace(override); rec != "" {
		return rec
	}
	if len(v.Recommendations) > 0 {
		return v.Recommendations[0]
	}
	return ""
}

// SupportTicketSubject builds the ticket subject from plate and recommendation.
func SupportTicketSubject(v VehicleHealth, primaryRec string) string {
	label := strings.TrimSpace(v.Plate)
	if label == "" {
		label = v.VehicleID
	}
	if primaryRec == "" {
		return label + " — reliability"
	}
	return label + " — " + primaryRec
}

// SupportTicketSeverity maps recommendation + presence to a support severity.
func SupportTicketSeverity(v VehicleHealth, primaryRec string) string {
	switch primaryRec {
	case "check_power":
		return support.SeverityHigh
	case "await_signal":
		return support.SeverityMedium
	case "stale_device":
		if v.Presence == string(vehicles.PresenceOffline) {
			return support.SeverityHigh
		}
		return support.SeverityMedium
	default:
		if len(v.Recommendations) > 0 || v.Presence == string(vehicles.PresenceStale) || v.Presence == string(vehicles.PresenceOffline) {
			return support.SeverityMedium
		}
		return support.SeverityLow
	}
}

// SupportTicketDescription renders a plain-text diagnostic snapshot for the ticket body.
func SupportTicketDescription(v VehicleHealth, primaryRec, operatorNote string) string {
	var b strings.Builder
	b.WriteString("Reliability snapshot\n")
	b.WriteString("- Presence: ")
	b.WriteString(v.Presence)
	b.WriteByte('\n')
	if v.LastPositionAt != nil && !v.LastPositionAt.IsZero() {
		b.WriteString("- Last position: ")
		b.WriteString(v.LastPositionAt.UTC().Format(time.RFC3339))
		b.WriteByte('\n')
	}
	if v.ExtPower != nil {
		b.WriteString("- External power: ")
		if *v.ExtPower {
			b.WriteString("on")
		} else {
			b.WriteString("off")
		}
		b.WriteByte('\n')
	}
	if v.GsmSignal != nil {
		fmt.Fprintf(&b, "- GSM signal: %.0f\n", *v.GsmSignal)
	}
	if v.BatteryPct != nil {
		fmt.Fprintf(&b, "- Battery: %.0f%%\n", *v.BatteryPct)
	}
	if len(v.Recommendations) > 0 {
		b.WriteString("- Recommendations: ")
		b.WriteString(strings.Join(v.Recommendations, ", "))
		b.WriteByte('\n')
	}
	if primaryRec != "" {
		b.WriteString("- Primary recommendation: ")
		b.WriteString(primaryRec)
		b.WriteByte('\n')
	}
	if v.DiagUpdatedAt != nil && !v.DiagUpdatedAt.IsZero() {
		b.WriteString("- Diagnostics updated: ")
		b.WriteString(v.DiagUpdatedAt.UTC().Format(time.RFC3339))
		b.WriteByte('\n')
	}
	if v.DeviceID != "" {
		b.WriteString("- Device: ")
		b.WriteString(v.DeviceID)
		b.WriteByte('\n')
	}
	if note := strings.TrimSpace(operatorNote); note != "" {
		b.WriteString("\nOperator note\n")
		b.WriteString(note)
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}
