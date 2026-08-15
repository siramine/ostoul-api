package school

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
)

const (
	// EtaSourceOSRM is free-flow road duration/distance from OSRM.
	EtaSourceOSRM = routing.EtaSourceOSRM
	// EtaSourceHaversine is crow-flies distance ÷ speed (fallback).
	EtaSourceHaversine = routing.EtaSourceHaversine
)

// EstimateApproach returns distance (m) and ETA from vehicle → stop.
// Delegates to routing.EstimateApproach (OSRM free-flow with haversine fallback).
func EstimateApproach(
	ctx context.Context,
	rt routing.Client,
	lat, lng, stopLat, stopLng, speedKmh float64,
	now time.Time,
) (distM float64, etaAt time.Time, source string) {
	return routing.EstimateApproach(ctx, rt, lat, lng, stopLat, stopLng, speedKmh, now)
}
