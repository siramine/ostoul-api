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

	// Enriched presentation fields (OpenAPI Trip / TripDetail).
	Plate       string  `json:"plate,omitempty"`
	DriverName  string  `json:"driverName,omitempty"`
	From        string  `json:"from,omitempty"`
	To          string  `json:"to,omitempty"`
	Duration    string  `json:"duration,omitempty"`
	MaxSpeedKmh float64 `json:"maxSpeedKmh,omitempty"`
	HarshEvents int     `json:"harshEvents,omitempty"`
	AvgSpeedKmh float64 `json:"avgSpeedKmh,omitempty"`
	IdleMinutes float64 `json:"idleMinutes,omitempty"`
	FuelUsedL   float64 `json:"fuelUsedL,omitempty"`
	Stops       int     `json:"stops,omitempty"`

	// Rental attribution (join by checkout/return window; omit when none).
	RentalAgreementID string `json:"rentalAgreementId,omitempty"`
	CustomerID        string `json:"customerId,omitempty"`
}

type RoutePoint struct {
	Lat float64   `json:"lat"`
	Lng float64   `json:"lng"`
	T   time.Time `json:"t"`
}

type Route struct {
	TripID string       `json:"tripId"`
	Points []RoutePoint `json:"points"`
	// MatchedGeometry is OSRM snap-to-road [[lng,lat],…] when ?matched=1 succeeds (ephemeral R3a).
	MatchedGeometry [][]float64 `json:"matchedGeometry,omitempty"`
	// MatchedDistanceM is road distance from matchings when MatchedGeometry is set.
	MatchedDistanceM float64 `json:"matchedDistanceM,omitempty"`
	// Source is "osrm_match" when MatchedGeometry is present.
	Source string `json:"source,omitempty"`
}

type Event struct {
	Type  string   `json:"type"`
	At    time.Time `json:"at"`
	Label string   `json:"label,omitempty"`
	Lat   *float64 `json:"lat,omitempty"`
	Lng   *float64 `json:"lng,omitempty"`
}

type Series struct {
	Speed []float64 `json:"speed"`
	Fuel  []float64 `json:"fuel"`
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

// FormatDuration returns a short display duration (e.g. "2h 14m").
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return formatHM(h, m)
	}
	if m > 0 {
		return formatM(m)
	}
	s := int(d.Seconds())
	if s < 1 {
		s = 0
	}
	return formatS(s)
}

func formatHM(h, m int) string {
	return itoa(h) + "h " + itoa(m) + "m"
}

func formatM(m int) string {
	return itoa(m) + "m"
}

func formatS(s int) string {
	return itoa(s) + "s"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
