package maintenance

import (
	"context"
	"time"
)

// WorkOrder is a maintenance job.
type WorkOrder struct {
	ID        string
	TenantID  string
	VehicleID string
	Type      string
	Priority  string
	Status    string
	DueAt     time.Time
	Assignee  string
	CostMAD   *float64
}

// Service is the maintenance application boundary.
type Service interface {
	List(ctx context.Context, tenantID string) ([]WorkOrder, error)
	Create(ctx context.Context, tenantID string, wo WorkOrder) (WorkOrder, error)
}
