package support

import (
	"context"
	"time"
)

const (
	SeverityLow      = "low"
	SeverityMedium   = "medium"
	SeverityHigh     = "high"
	SeverityCritical = "critical"
)

const (
	StatusOpen       = "open"
	StatusInProgress = "in_progress"
	StatusWaiting    = "waiting"
	StatusResolved   = "resolved"
	StatusClosed     = "closed"
)

type Ticket struct {
	ID             string     `json:"id"`
	TenantID       string     `json:"tenantId"`
	Subject        string     `json:"subject"`
	Description    string     `json:"description,omitempty"`
	Severity       string     `json:"severity"`
	Status         string     `json:"status"`
	AssigneeUserID string     `json:"assigneeUserId,omitempty"`
	VehicleID      string     `json:"vehicleId,omitempty"`
	DeviceID       string     `json:"deviceId,omitempty"`
	SLADueAt       *time.Time `json:"slaDueAt,omitempty"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	CreatedBy      string     `json:"createdBy,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type Note struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	TicketID     string    `json:"ticketId"`
	AuthorUserID string    `json:"authorUserId,omitempty"`
	Body         string    `json:"body"`
	Internal     bool      `json:"internal"`
	CreatedAt    time.Time `json:"createdAt"`
}

type CreateTicketInput struct {
	Subject        string     `json:"subject"`
	Description    string     `json:"description"`
	Severity       string     `json:"severity"`
	AssigneeUserID string     `json:"assigneeUserId"`
	VehicleID      string     `json:"vehicleId"`
	DeviceID       string     `json:"deviceId"`
	SLADueAt       *time.Time `json:"slaDueAt"`
}

type PatchTicketInput struct {
	Subject        *string `json:"subject"`
	Description    *string `json:"description"`
	Severity       *string `json:"severity"`
	Status         *string `json:"status"`
	AssigneeUserID *string `json:"assigneeUserId"`
	VehicleID      *string `json:"vehicleId"`
	DeviceID       *string `json:"deviceId"`
}

type AddNoteInput struct {
	Body     string `json:"body"`
	Internal *bool  `json:"internal"`
}

type ListFilter struct {
	Status    string
	Severity  string
	VehicleID string
	OpenOnly  bool
	Limit     int
}

// Mailer is optional best-effort email (SMTP), not Kafka.
type Mailer interface {
	SendEmail(ctx context.Context, to, subject, body string) error
}

type Service interface {
	CreateTicket(ctx context.Context, tenantID, actorID string, in CreateTicketInput) (Ticket, error)
	GetTicket(ctx context.Context, tenantID, id string) (Ticket, error)
	ListTickets(ctx context.Context, tenantID string, f ListFilter) ([]Ticket, error)
	PatchTicket(ctx context.Context, tenantID, id string, in PatchTicketInput) (Ticket, error)
	ResolveTicket(ctx context.Context, tenantID, id string) (Ticket, error)
	CloseTicket(ctx context.Context, tenantID, id string) (Ticket, error)
	ListNotes(ctx context.Context, tenantID, ticketID string) ([]Note, error)
	AddNote(ctx context.Context, tenantID, ticketID, actorID string, in AddNoteInput) (Note, error)
}

// DefaultSLADue returns now+duration for severity.
func DefaultSLADue(severity string, now time.Time) time.Time {
	switch severity {
	case SeverityCritical:
		return now.Add(4 * time.Hour)
	case SeverityHigh:
		return now.Add(8 * time.Hour)
	case SeverityLow:
		return now.Add(72 * time.Hour)
	default:
		return now.Add(24 * time.Hour)
	}
}
