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

	// MatchedDistanceKm is OSRM /match road distance when persisted on finalize (R3b).
	// When set, DistanceKm is also updated to this value for reporting.
	MatchedDistanceKm *float64 `json:"matchedDistanceKm,omitempty"`
	// MatchedGeometry is OSRM snap-to-road [[lng,lat],…] when persisted on finalize.
	// Loaded on Get for route playback; omitted from list queries for payload size.
	MatchedGeometry [][]float64 `json:"-"`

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
	// MatchedGeometry is OSRM snap-to-road [[lng,lat],…] when ?matched=1 succeeds
	// (stored R3b preferred; else ephemeral R3a Match).
	MatchedGeometry [][]float64 `json:"matchedGeometry,omitempty"`
	// MatchedDistanceM is road distance from matchings when MatchedGeometry is set.
	MatchedDistanceM float64 `json:"matchedDistanceM,omitempty"`
	// Source is "osrm_match" when MatchedGeometry is present (stored or ephemeral).
	Source string `json:"source,omitempty"`
}

// HasStoredMatch reports whether the trip has persisted OSRM match geometry (R3b).
func (t Trip) HasStoredMatch() bool {
	return len(t.MatchedGeometry) >= 2
}

// ApplyStoredMatch copies persisted match onto a route response. Returns false if none.
func ApplyStoredMatch(route *Route, t Trip) bool {
	if route == nil || !t.HasStoredMatch() {
		return false
	}
	route.MatchedGeometry = t.MatchedGeometry
	if t.MatchedDistanceKm != nil {
		route.MatchedDistanceM = *t.MatchedDistanceKm * 1000
	}
	route.Source = "osrm_match"
	return true
}

// PreferMatchedPlayback is true when the trip ended outside hotWindow and has
// stored OSRM match geometry (TSO S6.5 — prefer road path over coarse crumbs).
func PreferMatchedPlayback(t Trip, hotWindow time.Duration) bool {
	if hotWindow <= 0 {
		hotWindow = 7 * 24 * time.Hour
	}
	if !t.HasStoredMatch() || t.EndedAt == nil {
		return false
	}
	return time.Since(*t.EndedAt) > hotWindow
}

// RoutePointsFromMatch builds breadcrumb points from stored [[lng,lat],…] geometry.
func RoutePointsFromMatch(t Trip) []RoutePoint {
	pts := make([]RoutePoint, 0, len(t.MatchedGeometry))
	for _, ll := range t.MatchedGeometry {
		if len(ll) < 2 {
			continue
		}
		pts = append(pts, RoutePoint{Lng: ll[0], Lat: ll[1]})
	}
	return pts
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
	// SaveMatch persists OSRM match on finalize and sets distance_km to the matched km.
	SaveMatch(ctx context.Context, tenantID, id string, matchedDistanceKm float64, geometry [][]float64) error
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
