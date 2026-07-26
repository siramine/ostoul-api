package drivers

import "context"

// Driver is a tenant-scoped driver roster entry.
type Driver struct {
	ID       string
	TenantID string
	Name     string
	Phone    string
	Status   string
	VehicleID string
}

// Service is the drivers application boundary.
type Service interface {
	List(ctx context.Context, tenantID string) ([]Driver, error)
	Get(ctx context.Context, tenantID, id string) (Driver, error)
	Create(ctx context.Context, tenantID string, name, phone string) (Driver, error)
}

// Repository persists drivers.
type Repository interface {
	List(ctx context.Context, tenantID string) ([]Driver, error)
	Get(ctx context.Context, tenantID, id string) (Driver, error)
	Create(ctx context.Context, d Driver) (Driver, error)
}
