package vehicles

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Status mirrors Ostoul UI vehicle states.
type Status string

const (
	StatusMoving       Status = "moving"
	StatusIdling       Status = "idling"
	StatusParked       Status = "parked"
	StatusOffline      Status = "offline"
	StatusMaintenance  Status = "maintenance"
	StatusCritical     Status = "critical"
)

// Vehicle is an Ostoul-owned fleet asset.
type Vehicle struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	FleetID   string    `json:"fleetId,omitempty"`
	Plate     string    `json:"plate"`
	Model     string    `json:"model"`
	Status    Status    `json:"status"`
	DeviceID  string    `json:"deviceId,omitempty"`
	DriverID  string    `json:"driverId,omitempty"`
	City      *string   `json:"city,omitempty"`
	Odo       *float64  `json:"odo,omitempty"`
	Fuel      *float64  `json:"fuel,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CreateInput registers a vehicle.
type CreateInput struct {
	FleetID string
	Plate   string
	Model   string
}

// UpdateInput patches vehicle fields.
type UpdateInput struct {
	FleetID string
	Plate   string
	Model   string
	Status  Status
	DeviceID string
}

// Repository persists vehicles.
type Repository interface {
	Create(ctx context.Context, v Vehicle) (Vehicle, error)
	Get(ctx context.Context, tenantID, id string) (Vehicle, error)
	List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[Vehicle], error)
	Update(ctx context.Context, v Vehicle) (Vehicle, error)
}

// Service is the vehicles application boundary.
type Service interface {
	Create(ctx context.Context, tenantID string, in CreateInput) (Vehicle, error)
	Get(ctx context.Context, tenantID, id string) (Vehicle, error)
	List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[Vehicle], error)
	Update(ctx context.Context, tenantID, id string, in UpdateInput) (Vehicle, error)
	AssignDriver(ctx context.Context, tenantID, vehicleID, driverID string) (Vehicle, error)
}
