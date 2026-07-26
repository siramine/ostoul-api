package analytics

import "context"

// OverviewStats are dashboard KPIs (placeholder).
type OverviewStats struct {
	ActiveVehicles int     `json:"activeVehicles"`
	ActiveTrips    int     `json:"activeTrips"`
	OpenAlerts     int     `json:"openAlerts"`
	DistanceKm24h  float64 `json:"distanceKm24h"`
}

// Service is the analytics application boundary.
type Service interface {
	Overview(ctx context.Context, tenantID string) (OverviewStats, error)
}
