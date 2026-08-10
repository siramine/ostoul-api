package fleets

import (
	"context"
	"time"
)

// Fleet is a logical grouping of vehicles (tenant-scoped).
type Fleet struct {
	ID        string     `json:"id"`
	TenantID  string     `json:"tenantId"`
	Name      string     `json:"name"`
	Region    string     `json:"region"`
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
}

// CreateInput creates a fleet.
type CreateInput struct {
	Name   string
	Region string
}

// Repository persists fleets.
type Repository interface {
	Create(ctx context.Context, f Fleet) (Fleet, error)
	Get(ctx context.Context, tenantID, id string) (Fleet, error)
	List(ctx context.Context, tenantID string) ([]Fleet, error)
	Update(ctx context.Context, f Fleet) (Fleet, error)
	Delete(ctx context.Context, tenantID, id string) error
	Restore(ctx context.Context, tenantID, id string) error
}

// Service is the fleets application boundary.
type Service interface {
	Create(ctx context.Context, tenantID string, in CreateInput) (Fleet, error)
	Get(ctx context.Context, tenantID, id string) (Fleet, error)
	List(ctx context.Context, tenantID string) ([]Fleet, error)
	Delete(ctx context.Context, tenantID, id string) error
	Restore(ctx context.Context, tenantID, id string) error
}
