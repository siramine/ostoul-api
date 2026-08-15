// Package construction is O13 construction / heavy-equipment (CX1 hours + CX2 worksites).
package construction

import (
	"context"
	"time"
)

const (
	SourceAuto      = "auto"
	SourceCAN       = "can"
	SourceEstimated = "estimated"
	SourceMixed     = "mixed"

	KindAfterHoursMovement  = "after_hours_movement"
	KindUnauthorizedSiteExit = "unauthorized_site_exit"

	MovementStatusOpen  = "open"
	MovementStatusAcked = "acked"
)

// Asset extends a vehicle with construction hour-meter metadata.
type Asset struct {
	TenantID        string     `json:"tenantId"`
	VehicleID       string     `json:"vehicleId"`
	EquipmentClass  string     `json:"equipmentClass,omitempty"`
	HourMeterSource string     `json:"hourMeterSource"` // auto | can | estimated
	Label           string     `json:"label,omitempty"`
	CurrentHours    *float64   `json:"currentHours,omitempty"`
	CurrentSource   string     `json:"currentSource,omitempty"` // can | estimated
	LastSampleAt    *time.Time `json:"lastSampleAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	// Plate is optional join enrichment for list UIs.
	Plate string `json:"plate,omitempty"`
}

// PatchAssetInput updates asset metadata.
type PatchAssetInput struct {
	EquipmentClass  *string `json:"equipmentClass"`
	HourMeterSource *string `json:"hourMeterSource"`
	Label           *string `json:"label"`
}

// HourEntry is one daily ledger row.
type HourEntry struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenantId"`
	VehicleID  string    `json:"vehicleId"`
	Day        string    `json:"day"` // YYYY-MM-DD UTC
	HoursStart float64   `json:"hoursStart"`
	HoursEnd   float64   `json:"hoursEnd"`
	DeltaHours float64   `json:"deltaHours"`
	Source     string    `json:"source"` // can | estimated | mixed
	UpdatedAt  time.Time `json:"updatedAt"`
	Plate      string    `json:"plate,omitempty"`
}

// ListHoursOpts filters ledger rows.
type ListHoursOpts struct {
	VehicleID string
	From      time.Time
	To        time.Time
	Limit     int
}

// UtilizationRow aggregates ledger deltas for a vehicle in a window.
type UtilizationRow struct {
	VehicleID    string  `json:"vehicleId"`
	Plate        string  `json:"plate,omitempty"`
	DeltaHours   float64 `json:"deltaHours"`
	WorkingHours float64 `json:"workingHours"`
	IdleHours    float64 `json:"idleHours"`
	OffHours     float64 `json:"offHours"`
	Source       string  `json:"source"` // dominant / mixed
	DayCount     int     `json:"dayCount"`
}

// UtilizationOpts scopes the utilization report.
type UtilizationOpts struct {
	From   time.Time
	To     time.Time
	SiteID string
}

// AdvanceResult is returned when the hours worker applies a sample.
type AdvanceResult struct {
	Applied   bool
	VehicleID string
	Hours     float64
	Delta     float64
	Source    string
	Day       string
}

// Worksite is a construction site bound to a geofence with schedule windows.
type Worksite struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenantId"`
	GeofenceID    string    `json:"geofenceId"`
	Name          string    `json:"name"`
	ProjectCode   string    `json:"projectCode,omitempty"`
	Contractor    string    `json:"contractor,omitempty"`
	ScheduleStart string    `json:"scheduleStart"` // HH:MM local to Timezone
	ScheduleEnd   string    `json:"scheduleEnd"`
	Timezone      string    `json:"timezone"`
	Active        bool      `json:"active"`
	Notes         string    `json:"notes,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	// GeofenceName is optional join enrichment for list UIs.
	GeofenceName string `json:"geofenceName,omitempty"`
}

// CreateWorksiteInput creates a worksite.
type CreateWorksiteInput struct {
	GeofenceID    string `json:"geofenceId"`
	Name          string `json:"name"`
	ProjectCode   string `json:"projectCode"`
	Contractor    string `json:"contractor"`
	ScheduleStart string `json:"scheduleStart"`
	ScheduleEnd   string `json:"scheduleEnd"`
	Timezone      string `json:"timezone"`
	Notes         string `json:"notes"`
}

// PatchWorksiteInput updates worksite metadata.
type PatchWorksiteInput struct {
	GeofenceID    *string `json:"geofenceId"`
	Name          *string `json:"name"`
	ProjectCode   *string `json:"projectCode"`
	Contractor    *string `json:"contractor"`
	ScheduleStart *string `json:"scheduleStart"`
	ScheduleEnd   *string `json:"scheduleEnd"`
	Timezone      *string `json:"timezone"`
	Active        *bool   `json:"active"`
	Notes         *string `json:"notes"`
}

// Assignment binds a vehicle to a worksite for a time window.
type Assignment struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenantId"`
	WorksiteID string     `json:"worksiteId"`
	VehicleID  string     `json:"vehicleId"`
	StartsAt   time.Time  `json:"startsAt"`
	EndsAt     *time.Time `json:"endsAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	Plate      string     `json:"plate,omitempty"`
	SiteName   string     `json:"siteName,omitempty"`
}

// CreateAssignmentInput assigns an asset to a worksite.
type CreateAssignmentInput struct {
	WorksiteID string     `json:"worksiteId"`
	VehicleID  string     `json:"vehicleId"`
	StartsAt   time.Time  `json:"startsAt"`
	EndsAt     *time.Time `json:"endsAt"`
}

// ListAssignmentsOpts filters assignments.
type ListAssignmentsOpts struct {
	WorksiteID string
	VehicleID  string
	ActiveAt   *time.Time
	Limit      int
}

// ActiveAssignment is an assignment joined with worksite fields for the site worker.
type ActiveAssignment struct {
	Assignment
	GeofenceID    string
	ScheduleStart string
	ScheduleEnd   string
	Timezone      string
	SiteActive    bool
}

// MovementEvent is an after-hours or unauthorized-exit case.
type MovementEvent struct {
	ID           string         `json:"id"`
	TenantID     string         `json:"tenantId"`
	VehicleID    string         `json:"vehicleId"`
	WorksiteID   string         `json:"worksiteId,omitempty"`
	GeofenceID   string         `json:"geofenceId,omitempty"`
	AssignmentID string         `json:"assignmentId,omitempty"`
	Kind         string         `json:"kind"`
	Status       string         `json:"status"`
	Lat          *float64       `json:"lat,omitempty"`
	Lng          *float64       `json:"lng,omitempty"`
	Detail       map[string]any `json:"detail,omitempty"`
	AlertID      string         `json:"alertId,omitempty"`
	DedupeKey    string         `json:"dedupeKey,omitempty"`
	OccurredAt   time.Time      `json:"occurredAt"`
	AckedAt      *time.Time     `json:"ackedAt,omitempty"`
	AckedBy      string         `json:"ackedBy,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	Plate        string         `json:"plate,omitempty"`
	SiteName     string         `json:"siteName,omitempty"`
}

// RecordMovementInput creates a deduped movement event (worker).
type RecordMovementInput struct {
	VehicleID    string
	WorksiteID   string
	GeofenceID   string
	AssignmentID string
	Kind         string
	Lat          *float64
	Lng          *float64
	Detail       map[string]any
	DedupeKey    string
	OccurredAt   time.Time
	AlertID      string
}

// ListMovementOpts filters movement events.
type ListMovementOpts struct {
	VehicleID  string
	WorksiteID string
	Kind       string
	Status     string
	From       time.Time
	To         time.Time
	Limit      int
}

// Service is the construction application boundary (CX1 + CX2).
type Service interface {
	GetAsset(ctx context.Context, tenantID, vehicleID string) (Asset, error)
	EnsureAsset(ctx context.Context, tenantID, vehicleID string) (Asset, error)
	PatchAsset(ctx context.Context, tenantID, vehicleID string, in PatchAssetInput) (Asset, error)
	ListAssets(ctx context.Context, tenantID string) ([]Asset, error)
	ListHours(ctx context.Context, tenantID string, opts ListHoursOpts) ([]HourEntry, error)
	Utilization(ctx context.Context, tenantID string, opts UtilizationOpts) ([]UtilizationRow, error)
	// AdvanceHours applies one position sample to the ledger (worker).
	AdvanceHours(ctx context.Context, tenantID, vehicleID string, at time.Time, canHours *float64, ignition bool) (AdvanceResult, error)
	// TenantHasConstruction reports plan entitlement (worker gate).
	TenantHasConstruction(ctx context.Context, tenantID string) (bool, error)

	ListWorksites(ctx context.Context, tenantID string) ([]Worksite, error)
	GetWorksite(ctx context.Context, tenantID, id string) (Worksite, error)
	CreateWorksite(ctx context.Context, tenantID string, in CreateWorksiteInput) (Worksite, error)
	PatchWorksite(ctx context.Context, tenantID, id string, in PatchWorksiteInput) (Worksite, error)

	CreateAssignment(ctx context.Context, tenantID string, in CreateAssignmentInput) (Assignment, error)
	ListAssignments(ctx context.Context, tenantID string, opts ListAssignmentsOpts) ([]Assignment, error)
	FindActiveAssignment(ctx context.Context, tenantID, vehicleID string, at time.Time) (ActiveAssignment, bool, error)

	ListMovementEvents(ctx context.Context, tenantID string, opts ListMovementOpts) ([]MovementEvent, error)
	AckMovementEvent(ctx context.Context, tenantID, id, userID string) (MovementEvent, error)
	RecordMovementEvent(ctx context.Context, tenantID string, in RecordMovementInput) (MovementEvent, bool, error)
	AttachMovementAlert(ctx context.Context, tenantID, eventID, alertID string) error
}
