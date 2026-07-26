package trips

import (
	"context"
	"time"
)

type Status string

const (
	StatusActive      Status = "active"
	StatusCompleted   Status = "completed"
	StatusInterrupted Status = "interrupted"
	StatusInvalid     Status = "invalid"
)

type Trip struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenantId"`
	VehicleID  string     `json:"vehicleId"`
	DriverID   string     `json:"driverId,omitempty"`
	Status     Status     `json:"status"`
	StartedAt  time.Time  `json:"startedAt"`
	EndedAt    *time.Time `json:"endedAt,omitempty"`
	DistanceKm float64    `json:"distanceKm"`
}

type Service interface {
	Get(ctx context.Context, tenantID, id string) (Trip, error)
	List(ctx context.Context, tenantID string) ([]Trip, error)
}

type Repository interface {
	Get(ctx context.Context, tenantID, id string) (Trip, error)
	List(ctx context.Context, tenantID string) ([]Trip, error)
	GetActive(ctx context.Context, tenantID, vehicleID string) (Trip, error)
	Create(ctx context.Context, t Trip) (Trip, error)
	Update(ctx context.Context, t Trip) (Trip, error)
}

type Detector interface {
	OnPosition(ctx context.Context, tenantID, vehicleID string, ignition bool, moving bool) error
}
