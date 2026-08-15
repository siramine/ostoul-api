package trackinglinks

import (
	"context"

	"github.com/ostoul/ostoul-api/internal/routing"
)

// SnapGeometry grids each [[lng,lat]] point to precisionM and drops consecutive duplicates.
// Returns nil when fewer than 2 distinct snapped points remain.
func SnapGeometry(coords [][]float64, precisionM int) [][]float64 {
	if len(coords) < 2 {
		return nil
	}
	out := make([][]float64, 0, len(coords))
	var prevLat, prevLng float64
	havePrev := false
	for _, c := range coords {
		if len(c) < 2 {
			continue
		}
		lng, lat := c[0], c[1]
		slat, slng := SnapCoordinate(lat, lng, precisionM)
		if havePrev && slat == prevLat && slng == prevLng {
			continue
		}
		out = append(out, []float64{slng, slat})
		prevLat, prevLng = slat, slng
		havePrev = true
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// BuildPublicRouteGeometry calls OSRM /route then snaps the polyline to precisionM.
// Returns nil geometry (not an error) when routing is off, pts < 2, or Route fails.
func BuildPublicRouteGeometry(ctx context.Context, client routing.Client, precisionM int, pts []routing.LatLng) [][]float64 {
	if !routing.Enabled(client) || len(pts) < 2 {
		return nil
	}
	res, err := client.Route(ctx, "", pts, routing.RouteOpts{
		Overview:   "simplified",
		Geometries: "geojson",
	})
	if err != nil || res == nil || len(res.Geometry) < 2 {
		return nil
	}
	raw := make([][]float64, 0, len(res.Geometry))
	for _, g := range res.Geometry {
		raw = append(raw, []float64{g.Lng, g.Lat})
	}
	return SnapGeometry(raw, precisionM)
}
