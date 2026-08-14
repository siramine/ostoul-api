// Package routing is the shared OSRM client for road distance, duration, and geometry.
// Empty OSTOUL_OSRM_URL disables routing; callers should fall back (e.g. haversine).
package routing

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrDisabled means OSTOUL_OSRM_URL is unset or the client was not constructed.
	ErrDisabled = errors.New("routing: disabled")
	// ErrNoRoute means OSRM returned code NoRoute (or empty routes).
	ErrNoRoute = errors.New("routing: no route")
	// ErrNoMatch means OSRM returned code NoMatch (or empty matchings).
	ErrNoMatch = errors.New("routing: no match")
)

// LatLng is WGS84 latitude / longitude.
type LatLng struct {
	Lat float64
	Lng float64
}

// RouteOpts controls OSRM /route response shape.
type RouteOpts struct {
	// Overview: full | simplified | false (default full).
	Overview string
	// Geometries: geojson | polyline (default geojson).
	Geometries string
}

// Leg is one segment between consecutive waypoints.
type Leg struct {
	DistanceM float64
	DurationS float64
}

// RouteResult is a single best route from OSRM.
type RouteResult struct {
	DistanceM float64
	DurationS float64
	Geometry  []LatLng
	Legs      []Leg
	Code      string
}

// MatchOpts controls OSRM /match response shape and trace metadata.
type MatchOpts struct {
	// Overview: full | simplified | false (default full).
	Overview string
	// Geometries: geojson | polyline (default geojson).
	Geometries string
	// Timestamps are optional UNIX-second stamps per input point (same length as pts).
	Timestamps []time.Time
	// Radiuses are optional GPS accuracy in meters per point (same length as pts).
	Radiuses []float64
	// Gaps: split | ignore (default split).
	Gaps string
	// Tidy asks OSRM to tidy noisy traces.
	Tidy bool
}

// MatchResult is snap-to-road geometry assembled from OSRM matchings.
type MatchResult struct {
	DistanceM  float64
	DurationS  float64
	Geometry   []LatLng
	Confidence float64 // mean confidence across matchings (0–1)
	Code       string
}

// TableResult is an OSRM /table duration/distance matrix (seconds / meters).
// Durations[i][j] is travel time from sources[i] to destinations[j] when
// using the default sources=destinations=all points.
type TableResult struct {
	Durations [][]float64 // seconds; NaN / missing → math.Inf(1) in callers if needed
	Distances [][]float64 // meters; may be nil if OSRM omitted annotations
	Code      string
}

// Config builds an OSRM HTTP client. Empty BaseURL → New returns nil (routing off).
type Config struct {
	BaseURL string
	Timeout time.Duration // default 2s
	Profile string        // OSRM profile path segment; default driving
}

// Client is the routing surface used by API, worker, and simulate.
// Implementations must be safe for concurrent use. A nil *OSRM is treated as disabled.
type Client interface {
	Enabled() bool
	Route(ctx context.Context, profile string, pts []LatLng, opts RouteOpts) (*RouteResult, error)
	Table(ctx context.Context, profile string, pts []LatLng) (*TableResult, error)
	Match(ctx context.Context, profile string, pts []LatLng, opts MatchOpts) (*MatchResult, error)
	Healthy(ctx context.Context) bool
}

// Enabled reports whether c is non-nil and configured.
func Enabled(c Client) bool {
	return c != nil && c.Enabled()
}
