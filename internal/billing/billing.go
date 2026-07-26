package billing

import "context"

// Subscription describes a tenant plan (placeholder).
type Subscription struct {
	TenantID string
	Plan     string
	Status   string
}

// Service is the billing application boundary.
type Service interface {
	GetSubscription(ctx context.Context, tenantID string) (Subscription, error)
}
