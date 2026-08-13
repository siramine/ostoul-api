package devices

import (
	"context"
	"time"
)

// State mirrors Ostoul UI device states.
type State string

const (
	StateOnline     State = "online"
	StateDelayed    State = "delayed"
	StateOffline    State = "offline"
	StateUnassigned State = "unassigned"
	StateUpdating   State = "updating"
	StateFailed     State = "failed"
)

// Kind distinguishes hardware trackers from virtual phone-GPS devices (O12 S3b).
type Kind string

const (
	KindHardware     Kind = "hardware"
	KindMobileDriver Kind = "mobile_driver"
)

// Device is Ostoul's device record. Traccar IDs are mapped, never exposed as primary keys.
type Device struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenantId"`
	IMEI            string     `json:"imei"`
	Serial          string     `json:"serial"`
	Model           string     `json:"model"`
	Kind            Kind       `json:"kind,omitempty"`
	VehicleID       string     `json:"vehicleId,omitempty"`
	State           State      `json:"state"`
	Firmware        string     `json:"firmware,omitempty"`
	Mapped          bool       `json:"mapped"`
	TraccarDeviceID string     `json:"-"` // infrastructure mapping only — never on public API
	LastMessageAt   time.Time  `json:"lastMessageAt,omitempty"`
	DeletedAt       *time.Time `json:"deletedAt,omitempty"`
	// Live diagnostics from vehicle_current_state (same source as reliability). Null when unknown.
	Signal        *float64   `json:"signal,omitempty"`
	Battery       *float64   `json:"battery,omitempty"`
	ExtPower      *bool      `json:"extPower,omitempty"`
	DiagUpdatedAt *time.Time `json:"diagUpdatedAt,omitempty"`
}

// Assignment is a historical link between a device and a vehicle.
type Assignment struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenantId"`
	DeviceID     string     `json:"deviceId"`
	VehicleID    string     `json:"vehicleId"`
	AssignedAt   time.Time  `json:"assignedAt"`
	UnassignedAt *time.Time `json:"unassignedAt,omitempty"`
	ActorID      string     `json:"actorId,omitempty"`
	Reason       string     `json:"reason,omitempty"`
}

// Mapping links Ostoul device IDs to Traccar device IDs.
type Mapping struct {
	OstoulDeviceID  string
	TraccarDeviceID string
	TenantID        string
	VehicleID       string // from devices.vehicle_id when known
}

// Mapper resolves Traccar ↔ Ostoul device identity.
type Mapper interface {
	OstoulID(ctx context.Context, traccarDeviceID string) (Mapping, error)
	TraccarID(ctx context.Context, ostoulDeviceID string) (Mapping, error)
	Upsert(ctx context.Context, m Mapping) error
}

// CommandPort sends outbound device commands and ensures Traccar device records
// (implemented by the Traccar adapter). Domain code must not import the Traccar
// package; wire this at the composition root.
// Send returns the vendor command id when known (empty string if the vendor omits it).
type CommandPort interface {
	Send(ctx context.Context, ostoulDeviceID, commandType string, attrs map[string]any) (commandID string, err error)
	EnsureDevice(ctx context.Context, uniqueID, name string) (traccarDeviceID string, err error)
}

// Repository persists devices.
type Repository interface {
	Get(ctx context.Context, tenantID, id string) (Device, error)
	List(ctx context.Context, tenantID string) ([]Device, error)
	Create(ctx context.Context, d Device) (Device, error)
	Update(ctx context.Context, d Device) (Device, error)
	SoftDelete(ctx context.Context, tenantID, id string) error
	Restore(ctx context.Context, tenantID, id string) error
}

// Service is the devices application boundary.
type Service interface {
	Provision(ctx context.Context, tenantID string, imei, serial, model string) (Device, error)
	Get(ctx context.Context, tenantID, id string) (Device, error)
	// GetByIMEI returns the live device for a tenant IMEI (not found if missing).
	GetByIMEI(ctx context.Context, tenantID, imei string) (Device, error)
	List(ctx context.Context, tenantID string) ([]Device, error)
	Configure(ctx context.Context, tenantID, id string, config map[string]any) (Device, error)
	Reboot(ctx context.Context, tenantID, id string) (Device, error)
	Assign(ctx context.Context, tenantID, id, vehicleID, actorID, reason string) (Device, error)
	Unassign(ctx context.Context, tenantID, id, actorID, reason string) (Device, error)
	ListAssignments(ctx context.Context, tenantID, id string) ([]Assignment, error)
	// EnsureMapping registers the device in Traccar and upserts device_mappings.
	// Used by seed/simulate to share the same path as Provision.
	EnsureMapping(ctx context.Context, tenantID, id string) (Device, error)
	// EnsureMobileDriver creates/returns the virtual phone-GPS device for a vehicle
	// (IMEI MOBILE-{vehicleId}, kind=mobile_driver). Skips Traccar mapping.
	EnsureMobileDriver(ctx context.Context, tenantID, vehicleID string) (Device, error)
	// FreshestHardwareLastMessage returns the newest last_message_at among hardware
	// devices assigned to the vehicle (zero if none).
	FreshestHardwareLastMessage(ctx context.Context, tenantID, vehicleID string) (time.Time, error)
	SoftDelete(ctx context.Context, tenantID, id string) error
	Restore(ctx context.Context, tenantID, id string) error
}
