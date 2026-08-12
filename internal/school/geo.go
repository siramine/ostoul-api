package school

import (
	"math"
	"time"
)

// HaversineM returns great-circle distance in meters between two WGS84 points.
func HaversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	toRad := math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLng := (lng2 - lng1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(a)))
}

// Point is a lat/lng pair for corridor math.
type Point struct {
	Lat float64
	Lng float64
}

// PickupTarget is a student still waiting at a stop (arrival_imminent worker).
type PickupTarget struct {
	StudentID string
	StopID    string
	Lat       float64
	Lng       float64
}

// SafetyAlert is a school_* alert row for ops boards.
type SafetyAlert struct {
	ID        string    `json:"id"`
	Severity  string    `json:"severity"`
	Type      string    `json:"type"`
	VehicleID string    `json:"vehicleId,omitempty"`
	Status    string    `json:"status"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Lat       *float64  `json:"lat,omitempty"`
	Lng       *float64  `json:"lng,omitempty"`
}

// DistanceToPolylineM returns the minimum distance from (lat,lng) to the
// polyline defined by ordered points (stop corridor proxy).
func DistanceToPolylineM(lat, lng float64, pts []Point) float64 {
	if len(pts) == 0 {
		return math.Inf(1)
	}
	if len(pts) == 1 {
		return HaversineM(lat, lng, pts[0].Lat, pts[0].Lng)
	}
	min := math.Inf(1)
	for i := 0; i < len(pts)-1; i++ {
		d := distanceToSegmentM(lat, lng, pts[i], pts[i+1])
		if d < min {
			min = d
		}
	}
	return min
}

func distanceToSegmentM(lat, lng float64, a, b Point) float64 {
	// Local equirectangular projection around point A for short school routes.
	const mPerDegLat = 111320.0
	cosLat := math.Cos(a.Lat * math.Pi / 180)
	mPerDegLng := mPerDegLat * cosLat
	if mPerDegLng < 1e-6 {
		mPerDegLng = 1e-6
	}
	ax, ay := 0.0, 0.0
	bx := (b.Lng - a.Lng) * mPerDegLng
	by := (b.Lat - a.Lat) * mPerDegLat
	px := (lng - a.Lng) * mPerDegLng
	py := (lat - a.Lat) * mPerDegLat
	ab2 := bx*bx + by*by
	if ab2 < 1e-6 {
		return HaversineM(lat, lng, a.Lat, a.Lng)
	}
	t := ((px-ax)*bx + (py-ay)*by) / ab2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cx := a.Lng + (t*bx)/mPerDegLng
	cy := a.Lat + (t*by)/mPerDegLat
	return HaversineM(lat, lng, cy, cx)
}
