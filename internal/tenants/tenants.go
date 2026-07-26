package tenants

import "context"

// Tenant is an Ostoul organization (multi-tenant root).
type Tenant struct {
	ID   string
	Name string
	Plan string
}

// Repository persists tenants.
type Repository interface {
	Get(ctx context.Context, id string) (Tenant, error)
	ListForUser(ctx context.Context, userID string) ([]Tenant, error)
}

// Service is the tenants application boundary.
type Service interface {
	Get(ctx context.Context, id string) (Tenant, error)
	ListMine(ctx context.Context, userID string) ([]Tenant, error)
}

// Resolver extracts tenant from request context (header / JWT claim).
type Resolver interface {
	Resolve(ctx context.Context, hint string) (string, error)
}
