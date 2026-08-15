package routing

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/pkg/geo"
)

const (
	// EtaSourceOSRM is free-flow road duration/distance from OSRM.
	EtaSourceOSRM = "osrm"
	// EtaSourceHaversine is crow-flies distance ÷ speed (fallback).
	EtaSourceHaversine = "haversine"
)

// EstimateApproach returns distance (m) and ETA from origin → destination.
// When routing is enabled and Route succeeds, uses OSRM DistanceM / DurationS.
// Otherwise haversine ÷ max(speedKmh, 20). Never returns an error — OSRM failures fall back.
func EstimateApproach(
	ctx context.Context,
	rt Client,
	lat, lng, destLat, destLng, speedKmh float64,
	now time.Time,
) (distM float64, etaAt time.Time, source string) {
	if Enabled(rt) {
		res, err := rt.Route(ctx, "", []LatLng{
			{Lat: lat, Lng: lng},
			{Lat: destLat, Lng: destLng},
		}, RouteOpts{Overview: "false"})
		if err == nil && res != nil {
			return res.DistanceM, now.Add(time.Duration(res.DurationS * float64(time.Second))), EtaSourceOSRM
		}
	}
	return haversineApproach(lat, lng, destLat, destLng, speedKmh, now)
}

func haversineApproach(lat, lng, destLat, destLng, speedKmh float64, now time.Time) (float64, time.Time, string) {
	dist := geo.HaversineM(lat, lng, destLat, destLng)
	if speedKmh < 5 {
		speedKmh = 20
	}
	etaSec := dist / (speedKmh * 1000.0 / 3600.0)
	return dist, now.Add(time.Duration(etaSec) * time.Second), EtaSourceHaversine
}
