package dispatch

import "context"

// Assignment is a placeholder for job/dispatch allocation.
type Assignment struct {
	ID        string
	TenantID  string
	VehicleID string
	DriverID  string
	Status    string
}

// Service is the dispatch application boundary.
type Service interface {
	Assign(ctx context.Context, tenantID, vehicleID, driverID string) (Assignment, error)
}
