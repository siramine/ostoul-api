package users

import "context"

// User is an Ostoul console user.
type User struct {
	ID     string
	TenantID string
	Name   string
	Email  string
	Role   string
	Status string
	MFA    bool
}

// Repository persists users.
type Repository interface {
	Get(ctx context.Context, tenantID, id string) (User, error)
	List(ctx context.Context, tenantID string) ([]User, error)
	Create(ctx context.Context, u User) (User, error)
}

// Service is the users application boundary.
type Service interface {
	Invite(ctx context.Context, tenantID string, name, email, role string) (User, error)
	List(ctx context.Context, tenantID string) ([]User, error)
}
