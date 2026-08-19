package reliability

import (
	"time"

	"github.com/ostoul/ostoul-api/internal/vehicles"
)

// TicketSummary is a lightweight open support ticket row for ops context.
type TicketSummary struct {
	ID        string     `json:"id"`
	Subject   string     `json:"subject"`
	Severity  string     `json:"severity"`
	Status    string     `json:"status"`
	SLADueAt  *time.Time `json:"slaDueAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

// InstallSessionSummary is a lightweight active install session row for ops context.
type InstallSessionSummary struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	DeviceID  string    `json:"deviceId"`
	CreatedAt time.Time `json:"createdAt"`
}

// OpsAction is a suggested next step for an operator triaging vehicle health.
type OpsAction struct {
	Code   string `json:"code"`
	Target string `json:"target,omitempty"`
}

const (
	ActionCreateSupportTicket  = "create_support_ticket"
	ActionViewSupportTicket    = "view_support_ticket"
	ActionCreateInstallSession = "create_install_session"
	ActionViewInstallSession   = "view_install_session"
)

// WarrantyHint is active device warranty metadata for ops triage.
type WarrantyHint struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	Provider string    `json:"provider,omitempty"`
	EndsAt   time.Time `json:"endsAt"`
}

// RMAHint is an in-flight RMA case linked to the vehicle device.
type RMAHint struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// VehicleOpsContext aggregates reliability health with related support/install work.
type VehicleOpsContext struct {
	Vehicle               VehicleHealth           `json:"vehicle"`
	OpenTickets           []TicketSummary         `json:"openTickets"`
	ActiveInstallSessions []InstallSessionSummary `json:"activeInstallSessions"`
	Warranty              *WarrantyHint           `json:"warranty,omitempty"`
	OpenRMACases          []RMAHint               `json:"openRmaCases,omitempty"`
	Actions               []OpsAction             `json:"actions"`
}

// SuggestedActions returns deterministic next-step codes from health and related rows.
func SuggestedActions(v VehicleHealth, openTickets []TicketSummary, activeInstalls []InstallSessionSummary) []OpsAction {
	out := make([]OpsAction, 0, len(openTickets)+len(activeInstalls)+2)
	for _, t := range openTickets {
		out = append(out, OpsAction{Code: ActionViewSupportTicket, Target: t.ID})
	}
	for _, s := range activeInstalls {
		out = append(out, OpsAction{Code: ActionViewInstallSession, Target: s.ID})
	}
	if len(openTickets) == 0 && len(v.Recommendations) > 0 {
		out = append(out, OpsAction{Code: ActionCreateSupportTicket})
	}
	needsFieldVisit := v.DeviceID == "" ||
		v.Presence == string(vehicles.PresenceStale) ||
		v.Presence == string(vehicles.PresenceOffline)
	if needsFieldVisit && len(activeInstalls) == 0 {
		out = append(out, OpsAction{Code: ActionCreateInstallSession})
	}
	return out
}
