package geo

import "math"

// Point is a lat/lng pair for polyline distance math.
type Point struct {
	Lat float64
	Lng float64
}

// DistanceToPolylineM returns the minimum distance from (lat,lng) to the
// polyline defined by ordered points (job/school corridor proxy).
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
