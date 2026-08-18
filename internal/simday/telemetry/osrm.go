package telemetry

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

// Morocco hubs used as OD waypoints for background road-following.
var moroccoHubs = []LatLng{
	{33.5731, -7.5898},
	{34.0209, -6.8416},
	{33.8935, -5.5473},
	{34.0181, -5.0078},
	{31.6295, -7.9811},
	{30.4278, -9.5981},
	{35.7595, -5.8340},
	{34.2610, -6.5802},
	{32.2940, -9.2340},
	{35.1681, -2.9287},
	{34.6814, -1.9086},
	{31.5085, -9.7595},
	{33.5951, -7.6188},
	{33.5883, -7.6114},
	{33.9547, -6.8560},
	{34.0331, -6.8350},
}

type routePath struct {
	points []LatLng
	idx    int
	frac   float64
}

type osrmRouter struct {
	client  routing.Client
	profile string
}

func newOSRMRouter(base string, timeout time.Duration, profile string) *osrmRouter {
	c := routing.New(routing.Config{BaseURL: base, Timeout: timeout, Profile: profile})
	if c == nil {
		return nil
	}
	return &osrmRouter{client: c, profile: c.DefaultProfile()}
}

func (r *osrmRouter) route(ctx context.Context, from, to LatLng) (*routePath, float64, error) {
	res, err := r.client.Route(ctx, r.profile, []routing.LatLng{
		{Lat: from.Lat, Lng: from.Lng},
		{Lat: to.Lat, Lng: to.Lng},
	}, routing.RouteOpts{Overview: "full", Geometries: "geojson"})
	if err != nil {
		return nil, 0, err
	}
	if len(res.Geometry) < 2 {
		return nil, 0, fmt.Errorf("osrm empty geometry")
	}
	pts := make([]LatLng, len(res.Geometry))
	for i, p := range res.Geometry {
		pts[i] = LatLng{Lat: p.Lat, Lng: p.Lng}
	}
	avgKmh := 50.0
	if res.DurationS > 1 {
		avgKmh = (res.DistanceM / 1000.0) / (res.DurationS / 3600.0)
		avgKmh = clamp(avgKmh, 20, 110)
	}
	return &routePath{points: pts}, avgKmh, nil
}

func (d *Device) ensureRoute(ctx context.Context, router *osrmRouter, now time.Time) {
	if router == nil {
		return
	}
	if d.route != nil && d.route.idx < len(d.route.points)-1 {
		return
	}
	if now.Before(d.routeFailUntil) {
		return
	}
	from := LatLng{Lat: d.Lat, Lng: d.Lng}
	to := pickDestination(d, from)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	path, avgKmh, err := router.route(ctx, from, to)
	if err != nil {
		d.route = nil
		d.routeFailUntil = now.Add(30 * time.Second)
		return
	}
	d.route = path
	d.routeFailUntil = time.Time{}
	if d.SpeedKmh < 15 {
		d.SpeedKmh = avgKmh
	}
}

func pickDestination(d *Device, from LatLng) LatLng {
	if m := d.snapshotMission(); m != nil && m.WaypointIdx < len(m.Waypoints) {
		return m.Waypoints[m.WaypointIdx]
	}
	hubs := hubPoolForDevice(d)
	h := fnv32(fmt.Sprintf("%s:%s:%d", d.VehicleID, d.OstoulDeviceID, d.PosSeq))
	n := len(hubs)
	for i := 0; i < n; i++ {
		cand := hubs[int(h+uint32(i))%n]
		if haversineKm(from, cand) >= 5 {
			return cand
		}
	}
	br := float64((h >> 8) % 360)
	dist := 8 + float64((h>>16)%18)
	lat, lng := destination(from.Lat, from.Lng, br, dist)
	return LatLng{Lat: lat, Lng: lng}
}

func hubPoolForDevice(d *Device) []LatLng {
	raw := simfixture.HubPoolForVertical(d.Vertical)
	out := make([]LatLng, len(raw))
	for i, p := range raw {
		out[i] = LatLng{Lat: p[0], Lng: p[1]}
	}
	return out
}

func (d *Device) stepAlongRoute(distKm float64) bool {
	if d.route == nil || len(d.route.points) < 2 {
		return false
	}
	remaining := distKm
	moved := false
	for remaining > 1e-9 && d.route.idx < len(d.route.points)-1 {
		a := d.route.points[d.route.idx]
		b := d.route.points[d.route.idx+1]
		segKm := haversineKm(a, b)
		if segKm < 1e-6 {
			d.route.idx++
			d.route.frac = 0
			continue
		}
		left := segKm * (1 - d.route.frac)
		d.Heading = bearingDeg(a, b)
		if remaining < left {
			d.route.frac += remaining / segKm
			d.Lat = a.Lat + (b.Lat-a.Lat)*d.route.frac
			d.Lng = a.Lng + (b.Lng-a.Lng)*d.route.frac
			remaining = 0
			moved = true
			break
		}
		remaining -= left
		d.route.idx++
		d.route.frac = 0
		d.Lat, d.Lng = b.Lat, b.Lng
		moved = true
	}
	if d.route.idx >= len(d.route.points)-1 {
		d.route = nil
	}
	return moved
}

func haversineKm(a, b LatLng) float64 {
	const r = 6371.0
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h)))
}

func bearingDeg(a, b LatLng) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	y := math.Sin(dLng) * math.Cos(lat2)
	x := math.Cos(lat1)*math.Sin(lat2) - math.Sin(lat1)*math.Cos(lat2)*math.Cos(dLng)
	return math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
}
