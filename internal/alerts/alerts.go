package alerts

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Severity and Status mirror Ostoul UI.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityWarning  Severity = "warning"
	SeverityInfo     Severity = "info"
)

type Status string

const (
	StatusActive       Status = "active"
	StatusAcknowledged Status = "acknowledged"
	StatusResolved     Status = "resolved"
)

// Alert is an Ostoul business alert.
type Alert struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	Severity   Severity  `json:"severity"`
	Type       string    `json:"type"`
	VehicleID  string    `json:"vehicleId,omitempty"`
	Status     Status    `json:"status"`
	AssignedTo string    `json:"assignedTo,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	// Time mirrors CreatedAt for OpenAPI Alert.time.
	Time time.Time `json:"time"`

	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	AcknowledgedBy string     `json:"acknowledgedBy,omitempty"`
	ResolvedBy     string     `json:"resolvedBy,omitempty"`

	// Notes is dispatcher-only free text (persisted; not shown to drivers).
	Notes string `json:"notes,omitempty"`

	// Lat/Lng are the vehicle position at trigger time (nil for offline / legacy rows).
	Lat *float64 `json:"lat,omitempty"`
	Lng *float64 `json:"lng,omitempty"`

	// Enriched presentation fields.
	Plate      string `json:"plate,omitempty"`
	DriverName string `json:"driverName,omitempty"`
	City       string `json:"city,omitempty"`
	Location   string `json:"location,omitempty"`

	// Rental attribution (join by checkout/return window; omit when none).
	RentalAgreementID string `json:"rentalAgreementId,omitempty"`
	CustomerID        string `json:"customerId,omitempty"`
}

// Service is the alerts application boundary.
type Service interface {
	List(ctx context.Context, tenantID string, p paging.Params, status Status) (paging.Result[Alert], error)
	Get(ctx context.Context, tenantID, id string) (Alert, error)
	Acknowledge(ctx context.Context, tenantID, id, actorID string) (Alert, error)
	Resolve(ctx context.Context, tenantID, id, actorID string) (Alert, error)
	Assign(ctx context.Context, tenantID, id, assignee string) (Alert, error)
	SetNotes(ctx context.Context, tenantID, id, notes string) (Alert, error)
}

// Repository persists alerts.
type Repository interface {
	List(ctx context.Context, tenantID string, p paging.Params, status Status) (paging.Result[Alert], error)
	Get(ctx context.Context, tenantID, id string) (Alert, error)
	Update(ctx context.Context, a Alert) (Alert, error)
	Create(ctx context.Context, a Alert) (Alert, error)
}

// Engine evaluates rules against events (placeholder).
type Engine interface {
	HandleEvent(ctx context.Context, eventType string, payload map[string]any) error
}
