package trips

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/routing"
)

// MatchTimeout caps OSRM /match on trip finalize and ephemeral route enrich.
const MatchTimeout = 8 * time.Second

// MatchTrace runs OSRM /match on GPS breadcrumbs. Returns nil result (not error)
// when routing is off, too few points, or Match fails — callers keep haversine/raw.
func MatchTrace(ctx context.Context, client routing.Client, points []RoutePoint) (*routing.MatchResult, error) {
	if !routing.Enabled(client) || len(points) < 2 {
		return nil, nil
	}
	pts := make([]routing.LatLng, 0, len(points))
	ts := make([]time.Time, 0, len(points))
	for _, p := range points {
		if p.Lat == 0 && p.Lng == 0 {
			continue
		}
		pts = append(pts, routing.LatLng{Lat: p.Lat, Lng: p.Lng})
		ts = append(ts, p.T)
	}
	if len(pts) < 2 {
		return nil, nil
	}

	mctx, cancel := context.WithTimeout(ctx, MatchTimeout)
	defer cancel()
	res, err := client.Match(mctx, "", pts, routing.MatchOpts{
		Overview:   "simplified",
		Geometries: "geojson",
		Timestamps: ts,
		Gaps:       "split",
		Tidy:       true,
	})
	if err != nil || res == nil || len(res.Geometry) < 2 {
		return nil, err
	}
	return res, nil
}

// GeometryLngLat converts MatchResult geometry to API [[lng,lat],…] coords.
func GeometryLngLat(res *routing.MatchResult) [][]float64 {
	if res == nil {
		return nil
	}
	out := make([][]float64, 0, len(res.Geometry))
	for _, g := range res.Geometry {
		out = append(out, []float64{g.Lng, g.Lat})
	}
	return out
}

// ApplyMatchResult fills route matched fields from an OSRM MatchResult.
func ApplyMatchResult(route *Route, res *routing.MatchResult) {
	if route == nil || res == nil || len(res.Geometry) < 2 {
		return
	}
	route.MatchedGeometry = GeometryLngLat(res)
	route.MatchedDistanceM = res.DistanceM
	route.Source = "osrm_match"
}
