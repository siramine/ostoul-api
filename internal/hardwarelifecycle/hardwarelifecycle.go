// Package hardwarelifecycle is COMP-14 hardware lifecycle analytics and accessory registry.
package hardwarelifecycle

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/inventory"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

const (
	StageInStock    = "in_stock"
	StageInstalling = "installing"
	StageActive     = "active"
	StageRMAOpen    = "rma_open"
	StageRetired    = "retired"

	SIMAlertOrphanAssigned = "orphan_assigned"
	SIMAlertDeviceStale    = "device_stale"
	SIMAlertDeviceOffline  = "device_offline"
	SIMAlertInStockAging   = "in_stock_aging"

	DefaultSIMAgingDays = 90
	MaxAccessories      = 200

	SummaryHonesty = "Lifecycle stages are derived from stock, install, assignment, and RMA records. SIM alerts use connectivity heuristics, not carrier data usage."
)

var accessoryTypes = map[string]struct{}{
	"fuel_probe":   {},
	"temp_sensor":  {},
	"door_sensor":  {},
	"io_expander":  {},
	"camera":       {},
	"can_adapter":  {},
	"other":        {},
}

// SummaryOpts controls optional rollup sections (entitlement-aware).
type SummaryOpts struct {
	Days             int
	IncludeInstalls  bool
	IncludeWarranty  bool
}

// StatusCount is a label → count pair for stock rollups.
type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// StockRollup groups hardware and SIM stock by status.
type StockRollup struct {
	ItemsByStatus []StatusCount `json:"itemsByStatus"`
	SimsByStatus  []StatusCount `json:"simsByStatus"`
}

// InstallRollup is install session counts in the analytics window.
type InstallRollup struct {
	Started   int `json:"started"`
	Completed int `json:"completed"`
	Passed    int `json:"passed"`
	Failed    int `json:"failed"`
}

// FleetRollup is assigned-device presence split.
type FleetRollup struct {
	AssignedDevices  int `json:"assignedDevices"`
	UnassignedDevices int `json:"unassignedDevices"`
	Online           int `json:"online"`
	Stale            int `json:"stale"`
	Offline          int `json:"offline"`
}

// RMARollup is RMA case counts.
type RMARollup struct {
	Open            int `json:"open"`
	OpenedInWindow  int `json:"openedInWindow"`
	ClosedInWindow  int `json:"closedInWindow"`
}

// WarrantyRollup is active warranty counts.
type WarrantyRollup struct {
	Active       int `json:"active"`
	ExpiringSoon int `json:"expiringSoon"`
}

// SIMAlertCounts groups SIM heuristic alert totals.
type SIMAlertCounts struct {
	Total  int            `json:"total"`
	ByKind map[string]int `json:"byKind"`
}

// FailedInstallRow is one recent failed install session.
type FailedInstallRow struct {
	SessionID  string     `json:"sessionId"`
	DeviceID   string     `json:"deviceId"`
	VehicleID  string     `json:"vehicleId,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Summary is the tenant hardware lifecycle rollup.
type Summary struct {
	Days              int                `json:"days"`
	AsOf              time.Time          `json:"asOf"`
	Stock             StockRollup        `json:"stock"`
	Installs          *InstallRollup     `json:"installs,omitempty"`
	Fleet             FleetRollup        `json:"fleet"`
	RMA               *RMARollup         `json:"rma,omitempty"`
	Warranty          *WarrantyRollup    `json:"warranty,omitempty"`
	SIMAlerts         SIMAlertCounts     `json:"simAlerts"`
	TopFailedInstalls []FailedInstallRow `json:"topFailedInstalls,omitempty"`
	Honesty           string             `json:"honesty"`
}

// AssignmentRow is one device assignment history entry.
type AssignmentRow struct {
	ID           string     `json:"id"`
	VehicleID    string     `json:"vehicleId"`
	AssignedAt   time.Time  `json:"assignedAt"`
	UnassignedAt *time.Time `json:"unassignedAt,omitempty"`
	Reason       string     `json:"reason,omitempty"`
}

// InstallSummary is a lightweight install session row for device lifecycle.
type InstallSummary struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	VehicleID  string     `json:"vehicleId,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// WarrantySummary is active warranty metadata.
type WarrantySummary struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	Provider string    `json:"provider,omitempty"`
	EndsAt   time.Time `json:"endsAt"`
}

// RMASummary is an open/in-flight RMA case.
type RMASummary struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// OTASummary is the latest OTA campaign device row.
type OTASummary struct {
	CampaignID string    `json:"campaignId"`
	State      string    `json:"state"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Accessory is a registered installed accessory.
type Accessory struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenantId"`
	DeviceID      string     `json:"deviceId,omitempty"`
	VehicleID     string     `json:"vehicleId,omitempty"`
	AccessoryType string     `json:"accessoryType"`
	Label         string     `json:"label,omitempty"`
	Serial        string     `json:"serial,omitempty"`
	DeviceModelID string     `json:"deviceModelId,omitempty"`
	InstalledAt   time.Time  `json:"installedAt"`
	RemovedAt     *time.Time `json:"removedAt,omitempty"`
	Notes         string     `json:"notes,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// CreateAccessoryInput creates a registry row.
type CreateAccessoryInput struct {
	DeviceID      string `json:"deviceId"`
	VehicleID     string `json:"vehicleId"`
	AccessoryType string `json:"accessoryType"`
	Label         string `json:"label"`
	Serial        string `json:"serial"`
	DeviceModelID string `json:"deviceModelId"`
	Notes         string `json:"notes"`
}

// PatchAccessoryInput updates mutable accessory fields.
type PatchAccessoryInput struct {
	Label         *string    `json:"label"`
	Serial        *string    `json:"serial"`
	DeviceModelID *string    `json:"deviceModelId"`
	Notes         *string    `json:"notes"`
	RemovedAt     *time.Time `json:"removedAt"`
}

// SIMAlert is one heuristic SIM health row.
type SIMAlert struct {
	SimID    string `json:"simId"`
	ICCID    string `json:"iccid"`
	Kind     string `json:"kind"`
	DeviceID string `json:"deviceId,omitempty"`
	Carrier  string `json:"carrier,omitempty"`
}

// DeviceLifecycle is the per-device merged lifecycle read model.
type DeviceLifecycle struct {
	DeviceID    string           `json:"deviceId"`
	Stage       string           `json:"stage"`
	StockItem   *inventory.Item  `json:"stockItem,omitempty"`
	SIM         *inventory.SIM   `json:"sim,omitempty"`
	LastInstall *InstallSummary  `json:"lastInstall,omitempty"`
	Assignments []AssignmentRow  `json:"assignments"`
	Warranty    *WarrantySummary `json:"warranty,omitempty"`
	OpenRMA     *RMASummary      `json:"openRma,omitempty"`
	LastOTA     *OTASummary      `json:"lastOta,omitempty"`
	Accessories []Accessory      `json:"accessories"`
	Presence    string           `json:"presence,omitempty"`
	VehicleID   string           `json:"vehicleId,omitempty"`
}

// StageInput feeds deterministic stage computation.
type StageInput struct {
	HasOpenRMA      bool
	HasActiveInstall bool
	StockStatus     string
	DeviceVehicleID string
}

// ComputeStage returns lifecycle stage with rma_open > installing > active > in_stock > retired.
func ComputeStage(in StageInput) string {
	if in.HasOpenRMA {
		return StageRMAOpen
	}
	if in.HasActiveInstall {
		return StageInstalling
	}
	if in.StockStatus == inventory.StatusRetired {
		return StageRetired
	}
	if strings.TrimSpace(in.DeviceVehicleID) != "" {
		return StageActive
	}
	if in.StockStatus == inventory.StatusInStock || in.StockStatus == inventory.StatusReserved {
		return StageInStock
	}
	if in.StockStatus == inventory.StatusAssigned || in.StockStatus == inventory.StatusReturned {
		return StageInStock
	}
	return StageInStock
}

// NormalizeAccessoryType validates accessory type enum.
func NormalizeAccessoryType(v string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(v))
	if t == "" {
		return "", apperr.Validation("accessoryType required", apperr.FieldIssue{Field: "accessoryType", Issue: "required"})
	}
	if _, ok := accessoryTypes[t]; !ok {
		return "", apperr.Validation("invalid accessoryType", apperr.FieldIssue{Field: "accessoryType", Issue: "invalid"})
	}
	return t, nil
}

// NormalizeDays returns 7 or 30.
func NormalizeDays(days int) int {
	if days == 30 {
		return 30
	}
	return 7
}

// Service is the hardware lifecycle application boundary.
type Service interface {
	Summary(ctx context.Context, tenantID string, opts SummaryOpts) (Summary, error)
	DeviceLifecycle(ctx context.Context, tenantID, deviceID string, includeOTA bool) (DeviceLifecycle, error)
	SIMAlerts(ctx context.Context, tenantID string, kind string, agingDays int) ([]SIMAlert, error)
	ListAccessories(ctx context.Context, tenantID, deviceID, vehicleID string) ([]Accessory, error)
	CreateAccessory(ctx context.Context, tenantID string, in CreateAccessoryInput) (Accessory, error)
	PatchAccessory(ctx context.Context, tenantID, id string, in PatchAccessoryInput) (Accessory, error)
	DeleteAccessory(ctx context.Context, tenantID, id string) error
}
