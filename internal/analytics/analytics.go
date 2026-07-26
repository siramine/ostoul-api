package analytics

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
)

// OverviewStats are dashboard KPIs.
type OverviewStats struct {
	ActiveVehicles int     `json:"activeVehicles"`
	ActiveTrips    int     `json:"activeTrips"`
	OpenAlerts     int     `json:"openAlerts"`
	DistanceKm24h  float64 `json:"distanceKm24h"`
}

type StatusSegment struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type ActiveTrip struct {
	ID     string `json:"id,omitempty"`
	Plate  string `json:"plate"`
	Driver string `json:"driver"`
	From   string `json:"from"`
	To     string `json:"to"`
	Dist   string `json:"dist"`
	Dur    string `json:"dur"`
}

// Service is the analytics application boundary.
type Service interface {
	Overview(ctx context.Context, tenantID string) (OverviewStats, error)
	StatusDistribution(ctx context.Context, tenantID string) ([]StatusSegment, error)
	DistanceTrend(ctx context.Context, tenantID string, from, to time.Time) ([]float64, error)
	ActiveTrips(ctx context.Context, tenantID string) ([]ActiveTrip, error)
	RecentAlerts(ctx context.Context, tenantID string, limit int) ([]alerts.Alert, error)
}
