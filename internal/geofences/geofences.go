package geofences

import (
	"context"
	"math"
)

type Shape string

const (
	ShapePolygon Shape = "polygon"
	ShapeCircle  Shape = "circle"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type Geofence struct {
	ID        string   `json:"id"`
	TenantID  string   `json:"tenantId"`
	Name      string   `json:"name"`
	Shape     Shape    `json:"shape"`
	Active    bool     `json:"active"`
	CenterLat *float64 `json:"centerLat,omitempty"`
	CenterLng *float64 `json:"centerLng,omitempty"`
	RadiusM   *float64 `json:"radiusM,omitempty"`
	Ring      []Point  `json:"ring,omitempty"`
}

type CreateInput struct {
	Name      string
	Shape     Shape
	CenterLat *float64
	CenterLng *float64
	RadiusM   *float64
	Ring      []Point
}

type Service interface {
	List(ctx context.Context, tenantID string) ([]Geofence, error)
	Get(ctx context.Context, tenantID, id string) (Geofence, error)
	Create(ctx context.Context, tenantID string, in CreateInput) (Geofence, error)
	Update(ctx context.Context, tenantID, id string, in CreateInput) (Geofence, error)
	Delete(ctx context.Context, tenantID, id string) error
	SetActive(ctx context.Context, tenantID, id string, active bool) (Geofence, error)
}

type Repository interface {
	List(ctx context.Context, tenantID string) ([]Geofence, error)
	Get(ctx context.Context, tenantID, id string) (Geofence, error)
	Create(ctx context.Context, g Geofence) (Geofence, error)
	Update(ctx context.Context, g Geofence) (Geofence, error)
	Delete(ctx context.Context, tenantID, id string) error
	ListActive(ctx context.Context, tenantID string) ([]Geofence, error)
}

type Evaluator interface {
	OnPosition(ctx context.Context, tenantID, vehicleID string, lat, lng float64) error
}

func Contains(g Geofence, lat, lng float64) bool {
	switch g.Shape {
	case ShapeCircle:
		if g.CenterLat == nil || g.CenterLng == nil || g.RadiusM == nil {
			return false
		}
		return haversineM(*g.CenterLat, *g.CenterLng, lat, lng) <= *g.RadiusM
	case ShapePolygon:
		return pointInRing(g.Ring, lat, lng)
	default:
		return false
	}
}

func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLng := toRad(lng2 - lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return r * c
}

func pointInRing(ring []Point, lat, lng float64) bool {
	if len(ring) < 3 {
		return false
	}
	inside := false
	j := len(ring) - 1
	for i := 0; i < len(ring); i++ {
		yi, xi := ring[i].Lat, ring[i].Lng
		yj, xj := ring[j].Lat, ring[j].Lng
		intersect := ((yi > lat) != (yj > lat)) && (lng < (xj-xi)*(lat-yi)/(yj-yi)+xi)
		if intersect {
			inside = !inside
		}
		j = i
	}
	return inside
}
