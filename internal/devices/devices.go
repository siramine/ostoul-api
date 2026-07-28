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

// Device is Ostoul's device record. Traccar IDs are mapped, never exposed as primary keys.
type Device struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenantId"`
	IMEI            string    `json:"imei"`
	Serial          string    `json:"serial"`
	Model           string    `json:"model"`
	VehicleID       string    `json:"vehicleId,omitempty"`
	State           State     `json:"state"`
	Firmware        string    `json:"firmware,omitempty"`
	TraccarDeviceID string    `json:"-"` // infrastructure mapping only — never on public API
	LastMessageAt   time.Time `json:"lastMessageAt,omitempty"`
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

// CommandPort sends outbound device commands (implemented by the Traccar adapter).
// Domain code must not import the Traccar package; wire this at the composition root.
type CommandPort interface {
	Send(ctx context.Context, ostoulDeviceID, commandType string, attrs map[string]any) error
}

// Repository persists devices.
type Repository interface {
	Get(ctx context.Context, tenantID, id string) (Device, error)
	List(ctx context.Context, tenantID string) ([]Device, error)
	Create(ctx context.Context, d Device) (Device, error)
	Update(ctx context.Context, d Device) (Device, error)
}

// Service is the devices application boundary.
type Service interface {
	Provision(ctx context.Context, tenantID string, imei, serial, model string) (Device, error)
	Get(ctx context.Context, tenantID, id string) (Device, error)
	List(ctx context.Context, tenantID string) ([]Device, error)
	Configure(ctx context.Context, tenantID, id string, config map[string]any) (Device, error)
	Reboot(ctx context.Context, tenantID, id string) (Device, error)
	Unassign(ctx context.Context, tenantID, id string) (Device, error)
}
