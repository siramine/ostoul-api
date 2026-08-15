package trackinglinks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/routing"
)

// PublicRouteFingerprint keys vehicle (rounded ~11 m) + remaining stop coords.
func PublicRouteFingerprint(haveVehicle bool, vehicleLat, vehicleLng float64, remaining []routing.LatLng) string {
	parts := make([]string, 0, len(remaining)+1)
	if haveVehicle {
		olat := float64(int(vehicleLat*1e4)) / 1e4
		olng := float64(int(vehicleLng*1e4)) / 1e4
		parts = append(parts, fmt.Sprintf("v:%.4f,%.4f", olat, olng))
	}
	for _, p := range remaining {
		parts = append(parts, fmt.Sprintf("%.5f,%.5f", p.Lat, p.Lng))
	}
	return strings.Join(parts, ";")
}

// PublicRouteCacheKey is tenant|job|fingerprint|precision (same prefix as job route for invalidation).
func PublicRouteCacheKey(tenantID, jobID, fingerprint string, precisionM int) string {
	return tenantID + "|" + jobID + "|" + fingerprint + "|" + strconv.Itoa(precisionM)
}

// ResolvePublicRouteGeometry builds snapped free-flow geometry, using cache when provided.
// Never returns an error: OSRM off/failure → nil (omit polyline).
func ResolvePublicRouteGeometry(
	ctx context.Context,
	cache *ttlcache.Cache[[][]float64],
	client routing.Client,
	tenantID, jobID string,
	precisionM int,
	haveVehicle bool,
	vehicleLat, vehicleLng float64,
	remaining []routing.LatLng,
) [][]float64 {
	if !routing.Enabled(client) {
		return nil
	}
	pts := make([]routing.LatLng, 0, len(remaining)+1)
	if haveVehicle {
		pts = append(pts, routing.LatLng{Lat: vehicleLat, Lng: vehicleLng})
	}
	pts = append(pts, remaining...)
	if len(pts) < 2 {
		return nil
	}

	fp := PublicRouteFingerprint(haveVehicle, vehicleLat, vehicleLng, remaining)
	key := PublicRouteCacheKey(tenantID, jobID, fp, precisionM)
	if cache != nil {
		if cached, hit := cache.Get(key); hit {
			return cached
		}
	}

	geom := BuildPublicRouteGeometry(ctx, client, precisionM, pts)
	if len(geom) < 2 {
		return nil
	}
	if cache != nil {
		cache.Set(key, geom)
	}
	return geom
}
