// Package construction is O13 CX1 construction / heavy-equipment hours + utilization.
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
)

// Asset extends a vehicle with construction hour-meter metadata.
type Asset struct {
	TenantID         string     `json:"tenantId"`
	VehicleID        string     `json:"vehicleId"`
	EquipmentClass   string     `json:"equipmentClass,omitempty"`
	HourMeterSource  string     `json:"hourMeterSource"` // auto | can | estimated
	Label            string     `json:"label,omitempty"`
	CurrentHours     *float64   `json:"currentHours,omitempty"`
	CurrentSource    string     `json:"currentSource,omitempty"` // can | estimated
	LastSampleAt     *time.Time `json:"lastSampleAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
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
	VehicleID   string  `json:"vehicleId"`
	Plate       string  `json:"plate,omitempty"`
	DeltaHours  float64 `json:"deltaHours"`
	WorkingHours float64 `json:"workingHours"` // CX1: same as deltaHours
	IdleHours   float64 `json:"idleHours"`    // CX2
	OffHours    float64 `json:"offHours"`     // CX2
	Source      string  `json:"source"`       // dominant / mixed
	DayCount    int     `json:"dayCount"`
}

// UtilizationOpts scopes the utilization report.
type UtilizationOpts struct {
	From time.Time
	To   time.Time
}

// AdvanceResult is returned when the hours worker applies a sample.
type AdvanceResult struct {
	Applied     bool
	VehicleID   string
	Hours       float64
	Delta       float64
	Source      string
	Day         string
}

// Service is the construction application boundary (CX1).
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
}
