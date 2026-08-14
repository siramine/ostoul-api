package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

// Morocco hubs used as OD waypoints for road-following simulation.
var moroccoHubs = []latLng{
	{33.5731, -7.5898}, // Casablanca
	{34.0209, -6.8416}, // Rabat
	{33.8935, -5.5473}, // Meknes
	{34.0181, -5.0078}, // Fès
	{31.6295, -7.9811}, // Marrakech
	{30.4278, -9.5981}, // Agadir
	{35.7595, -5.8340}, // Tangier
	{34.2610, -6.5802}, // Kénitra
	{32.2940, -9.2340}, // Safi
	{35.1681, -2.9287}, // Nador
	{34.6814, -1.9086}, // Oujda
	{31.5085, -9.7595}, // Essaouira
	{33.5951, -7.6188}, // Casablanca — Maarif
	{33.5883, -7.6114}, // Casablanca — Anfa
	{33.9547, -6.8560}, // Salé
	{34.0331, -6.8350}, // Temara
}

type latLng struct {
	Lat float64
	Lng float64
}

type routePath struct {
	points []latLng
	idx    int
	frac   float64
}

type osrmRouter struct {
	base   string
	client *http.Client
}

func newOSRMRouter(base string, client *http.Client) *osrmRouter {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil
	}
	return &osrmRouter{base: base, client: client}
}

type osrmRouteResp struct {
	Code   string `json:"code"`
	Routes []struct {
		Distance float64 `json:"distance"`
		Duration float64 `json:"duration"`
		Geometry struct {
			Coordinates [][]float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"routes"`
}

func (r *osrmRouter) route(ctx context.Context, from, to latLng) (*routePath, float64, error) {
	u := fmt.Sprintf("%s/route/v1/driving/%.6f,%.6f;%.6f,%.6f?overview=full&geometries=geojson",
		r.base, from.Lng, from.Lat, to.Lng, to.Lat)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	res, err := r.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, 0, err
	}
	if res.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("osrm status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed osrmRouteResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, err
	}
	if !strings.EqualFold(parsed.Code, "Ok") || len(parsed.Routes) == 0 {
		return nil, 0, fmt.Errorf("osrm code %q", parsed.Code)
	}
	coords := parsed.Routes[0].Geometry.Coordinates
	if len(coords) < 2 {
		return nil, 0, fmt.Errorf("osrm empty geometry")
	}
	pts := make([]latLng, 0, len(coords))
	for _, c := range coords {
		if len(c) < 2 {
			continue
		}
		pts = append(pts, latLng{Lat: c[1], Lng: c[0]})
	}
	if len(pts) < 2 {
		return nil, 0, fmt.Errorf("osrm too few points")
	}
	avgKmh := 50.0
	if parsed.Routes[0].Duration > 1 {
		avgKmh = (parsed.Routes[0].Distance / 1000.0) / (parsed.Routes[0].Duration / 3600.0)
		avgKmh = clamp(avgKmh, 20, 110)
	}
	return &routePath{points: pts}, avgKmh, nil
}

func (d *simDevice) ensureRoute(ctx context.Context, router *osrmRouter, now time.Time) {
	if router == nil {
		return
	}
	if d.route != nil && d.route.idx < len(d.route.points)-1 {
		return
	}
	if now.Before(d.routeFailUntil) {
		return
	}
	from := latLng{Lat: d.Lat, Lng: d.Lng}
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

func pickDestination(d *simDevice, from latLng) latLng {
	h := fnv32(fmt.Sprintf("%s:%s:%d", d.VehicleID, d.OstoulDeviceID, d.PosSeq))
	n := len(moroccoHubs)
	for i := 0; i < n; i++ {
		cand := moroccoHubs[int(h+uint32(i))%n]
		if haversineKm(from, cand) >= 5 {
			return cand
		}
	}
	// Local loop: offset ~8–25 km then let OSRM snap to roads.
	br := float64((h >> 8) % 360)
	dist := 8 + float64((h>>16)%18)
	lat, lng := destination(from.Lat, from.Lng, br, dist)
	return latLng{Lat: lat, Lng: lng}
}

func (d *simDevice) stepAlongRoute(distKm float64) bool {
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

func haversineKm(a, b latLng) float64 {
	const r = 6371.0
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h)))
}

func bearingDeg(a, b latLng) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	y := math.Sin(dLng) * math.Cos(lat2)
	x := math.Cos(lat1)*math.Sin(lat2) - math.Sin(lat1)*math.Cos(lat2)*math.Cos(dLng)
	return math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
}
