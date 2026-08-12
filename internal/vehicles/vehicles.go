package vehicles

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Status mirrors Ostoul UI vehicle states.
type Status string

const (
	StatusMoving      Status = "moving"
	StatusIdling      Status = "idling"
	StatusParked      Status = "parked"
	StatusOffline     Status = "offline"
	StatusMaintenance Status = "maintenance"
	StatusCritical    Status = "critical"
)

// Vehicle is an Ostoul-owned fleet asset.
type Vehicle struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	FleetID      string    `json:"fleetId,omitempty"`
	BranchID     string    `json:"branchId,omitempty"`
	Plate        string    `json:"plate"`
	Model        string    `json:"model"`
	VIN          string    `json:"vin,omitempty"`
	ClassID      string    `json:"classId,omitempty"`
	GroupID      string    `json:"groupId,omitempty"`
	FuelType     string    `json:"fuelType,omitempty"`
	Year         int       `json:"year,omitempty"`
	Color        string    `json:"color,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	PhotoKey     string    `json:"-"`
	PhotoURL     string    `json:"photoUrl,omitempty"`
	Status       Status    `json:"status"`
	DeviceID     string    `json:"deviceId,omitempty"`
	DriverID     string    `json:"driverId,omitempty"`
	HitchAssetID string `json:"hitchAssetId,omitempty"`
	// SchoolPositionSource overrides tenant school_tenant_settings.position_source when set
	// (tracker|phone|hybrid). Empty means use tenant default (D3 hybrid).
	SchoolPositionSource string     `json:"schoolPositionSource,omitempty"`
	City                 *string    `json:"city,omitempty"`
	Odo                  *float64   `json:"odo,omitempty"`
	Fuel                 *float64   `json:"fuel,omitempty"`
	UpdatedAt            time.Time  `json:"updatedAt"`
	DeletedAt            *time.Time `json:"deletedAt,omitempty"`
}

// CreateInput registers a vehicle.
type CreateInput struct {
	FleetID  string
	BranchID string
	Plate    string
	Model    string
	VIN      string
	ClassID  string
	GroupID  string
	DeviceID string
	FuelType string
	Year     int
	Color    string
	Notes    string
}

// UpdateInput patches vehicle fields.
type UpdateInput struct {
	FleetID  string
	BranchID *string
	Plate    string
	Model    string
	VIN      string
	ClassID  string
	GroupID  string
	Status   Status
	DeviceID string
	FuelType string
	Year     *int
	Color    string
	Notes    string
	// SchoolPositionSource: nil = unchanged; "" = clear override; tracker|phone|hybrid = set.
	SchoolPositionSource *string
}

// ListFilter optionally scopes vehicle lists by branch.
type ListFilter struct {
	// BranchIDs when non-nil applies branch scope (empty slice = unassigned only).
	BranchIDs *[]string
	// BranchID filters to a single branch when set (Admin query param).
	BranchID string
	// IncludeDeleted includes soft-deleted rows in list results.
	IncludeDeleted bool
}

// Repository persists vehicles.
type Repository interface {
	Create(ctx context.Context, v Vehicle) (Vehicle, error)
	Get(ctx context.Context, tenantID, id string) (Vehicle, error)
	List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[Vehicle], error)
	ListFiltered(ctx context.Context, tenantID string, p paging.Params, f ListFilter) (paging.Result[Vehicle], error)
	Update(ctx context.Context, v Vehicle) (Vehicle, error)
	SetPhotoKey(ctx context.Context, tenantID, id, photoKey string) error
	SoftDelete(ctx context.Context, tenantID, id string) error
	Restore(ctx context.Context, tenantID, id string) error
}

// Service is the vehicles application boundary.
type Service interface {
	Create(ctx context.Context, tenantID string, in CreateInput) (Vehicle, error)
	Get(ctx context.Context, tenantID, id string) (Vehicle, error)
	List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[Vehicle], error)
	ListFiltered(ctx context.Context, tenantID string, p paging.Params, f ListFilter) (paging.Result[Vehicle], error)
	Update(ctx context.Context, tenantID, id string, in UpdateInput) (Vehicle, error)
	AssignDriver(ctx context.Context, tenantID, vehicleID, driverID string) (Vehicle, error)
	SetPhotoKey(ctx context.Context, tenantID, id, photoKey string) (Vehicle, error)
	SoftDelete(ctx context.Context, tenantID, id string) error
	Restore(ctx context.Context, tenantID, id string) error
}
