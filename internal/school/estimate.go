package school

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
)

const (
	// EtaSourceOSRM is free-flow road duration/distance from OSRM.
	EtaSourceOSRM = "osrm"
	// EtaSourceHaversine is crow-flies distance ÷ speed (fallback).
	EtaSourceHaversine = "haversine"
)

// EstimateApproach returns distance (m) and ETA from vehicle → stop.
// When routing is enabled and Route succeeds, uses OSRM DistanceM / DurationS.
// Otherwise haversine ÷ max(speedKmh, 20). Never returns an error — OSRM failures fall back.
func EstimateApproach(
	ctx context.Context,
	rt routing.Client,
	lat, lng, stopLat, stopLng, speedKmh float64,
	now time.Time,
) (distM float64, etaAt time.Time, source string) {
	if routing.Enabled(rt) {
		res, err := rt.Route(ctx, "", []routing.LatLng{
			{Lat: lat, Lng: lng},
			{Lat: stopLat, Lng: stopLng},
		}, routing.RouteOpts{Overview: "false"})
		if err == nil && res != nil {
			return res.DistanceM, now.Add(time.Duration(res.DurationS * float64(time.Second))), EtaSourceOSRM
		}
	}
	return haversineApproach(lat, lng, stopLat, stopLng, speedKmh, now)
}

func haversineApproach(lat, lng, stopLat, stopLng, speedKmh float64, now time.Time) (float64, time.Time, string) {
	dist := HaversineM(lat, lng, stopLat, stopLng)
	if speedKmh < 5 {
		speedKmh = 20
	}
	etaSec := dist / (speedKmh * 1000.0 / 3600.0)
	return dist, now.Add(time.Duration(etaSec) * time.Second), EtaSourceHaversine
}
