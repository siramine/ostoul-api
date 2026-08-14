package routing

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

// OSRM is an HTTP client for osrm-routed.
type OSRM struct {
	base    string
	profile string
	client  *http.Client
}

// New returns an OSRM client, or nil when BaseURL is empty (routing disabled).
func New(cfg Config) *OSRM {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		return nil
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	profile := strings.TrimSpace(cfg.Profile)
	if profile == "" {
		profile = "driving"
	}
	return &OSRM{
		base:    base,
		profile: profile,
		client:  &http.Client{Timeout: timeout},
	}
}

// Enabled reports that this client has a configured base URL.
func (c *OSRM) Enabled() bool {
	return c != nil && c.base != ""
}

// DefaultProfile returns the configured profile (usually "driving").
func (c *OSRM) DefaultProfile() string {
	if c == nil || c.profile == "" {
		return "driving"
	}
	return c.profile
}

type osrmRouteResp struct {
	Code   string `json:"code"`
	Routes []struct {
		Distance float64 `json:"distance"`
		Duration float64 `json:"duration"`
		Geometry struct {
			Coordinates [][]float64 `json:"coordinates"`
		} `json:"geometry"`
		Legs []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
		} `json:"legs"`
	} `json:"routes"`
}

// Route calls OSRM /route/v1/{profile}/{coords}.
// Empty profile uses the client default. Requires at least two points.
func (c *OSRM) Route(ctx context.Context, profile string, pts []LatLng, opts RouteOpts) (*RouteResult, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("routing: need at least 2 points")
	}
	if strings.TrimSpace(profile) == "" {
		profile = c.profile
	}
	overview := opts.Overview
	if overview == "" {
		overview = "full"
	}
	geometries := opts.Geometries
	if geometries == "" {
		geometries = "geojson"
	}

	var b strings.Builder
	b.WriteString(c.base)
	b.WriteString("/route/v1/")
	b.WriteString(profile)
	b.WriteByte('/')
	for i, p := range pts {
		if i > 0 {
			b.WriteByte(';')
		}
		fmt.Fprintf(&b, "%.6f,%.6f", p.Lng, p.Lat)
	}
	b.WriteString("?overview=")
	b.WriteString(overview)
	b.WriteString("&geometries=")
	b.WriteString(geometries)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("routing: osrm status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed osrmRouteResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if strings.EqualFold(parsed.Code, "NoRoute") || len(parsed.Routes) == 0 {
		return nil, fmt.Errorf("%w: code %q", ErrNoRoute, parsed.Code)
	}
	if !strings.EqualFold(parsed.Code, "Ok") {
		return nil, fmt.Errorf("routing: osrm code %q", parsed.Code)
	}

	rt := parsed.Routes[0]
	out := &RouteResult{
		DistanceM: rt.Distance,
		DurationS: rt.Duration,
		Code:      parsed.Code,
	}
	if len(rt.Legs) > 0 {
		out.Legs = make([]Leg, len(rt.Legs))
		for i, leg := range rt.Legs {
			out.Legs[i] = Leg{DistanceM: leg.Distance, DurationS: leg.Duration}
		}
	}
	if overview != "false" && geometries == "geojson" {
		coords := rt.Geometry.Coordinates
		if len(coords) < 2 {
			return nil, fmt.Errorf("routing: empty geometry")
		}
		out.Geometry = make([]LatLng, 0, len(coords))
		for _, cxy := range coords {
			if len(cxy) < 2 {
				continue
			}
			out.Geometry = append(out.Geometry, LatLng{Lat: cxy[1], Lng: cxy[0]})
		}
		if len(out.Geometry) < 2 {
			return nil, fmt.Errorf("routing: too few geometry points")
		}
	}
	return out, nil
}

// maxMatchPoints is OSRM's typical map-matching coordinate cap; larger traces are chunked.
const maxMatchPoints = 100

type osrmMatchResp struct {
	Code      string `json:"code"`
	Matchings []struct {
		Distance   float64 `json:"distance"`
		Duration   float64 `json:"duration"`
		Confidence float64 `json:"confidence"`
		Geometry   struct {
			Coordinates [][]float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"matchings"`
}

// Match calls OSRM /match/v1/{profile}/{coords}. Chunks when len(pts) > maxMatchPoints.
// Empty profile uses the client default. Requires at least two points.
func (c *OSRM) Match(ctx context.Context, profile string, pts []LatLng, opts MatchOpts) (*MatchResult, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("routing: need at least 2 points")
	}
	if strings.TrimSpace(profile) == "" {
		profile = c.profile
	}
	if len(opts.Timestamps) > 0 && len(opts.Timestamps) != len(pts) {
		return nil, fmt.Errorf("routing: timestamps length must match points")
	}
	if len(opts.Radiuses) > 0 && len(opts.Radiuses) != len(pts) {
		return nil, fmt.Errorf("routing: radiuses length must match points")
	}

	if len(pts) <= maxMatchPoints {
		return c.matchOnce(ctx, profile, pts, opts)
	}

	// Chunk with 1-point overlap so consecutive segments share an endpoint.
	out := &MatchResult{Code: "Ok"}
	var confSum float64
	var confN int
	for start := 0; start < len(pts); {
		end := start + maxMatchPoints
		if end > len(pts) {
			end = len(pts)
		}
		chunkOpts := opts
		if len(opts.Timestamps) > 0 {
			chunkOpts.Timestamps = opts.Timestamps[start:end]
		}
		if len(opts.Radiuses) > 0 {
			chunkOpts.Radiuses = opts.Radiuses[start:end]
		}
		part, err := c.matchOnce(ctx, profile, pts[start:end], chunkOpts)
		if err != nil {
			return nil, err
		}
		out.DistanceM += part.DistanceM
		out.DurationS += part.DurationS
		if part.Confidence > 0 {
			confSum += part.Confidence
			confN++
		}
		geom := part.Geometry
		if start > 0 && len(geom) > 0 && len(out.Geometry) > 0 {
			// Drop duplicate join point when chunks overlap.
			geom = geom[1:]
		}
		out.Geometry = append(out.Geometry, geom...)
		if end >= len(pts) {
			break
		}
		start = end - 1
	}
	if confN > 0 {
		out.Confidence = confSum / float64(confN)
	}
	if len(out.Geometry) < 2 {
		return nil, fmt.Errorf("%w: empty chunked geometry", ErrNoMatch)
	}
	return out, nil
}

func (c *OSRM) matchOnce(ctx context.Context, profile string, pts []LatLng, opts MatchOpts) (*MatchResult, error) {
	overview := opts.Overview
	if overview == "" {
		overview = "full"
	}
	geometries := opts.Geometries
	if geometries == "" {
		geometries = "geojson"
	}

	var b strings.Builder
	b.WriteString(c.base)
	b.WriteString("/match/v1/")
	b.WriteString(profile)
	b.WriteByte('/')
	for i, p := range pts {
		if i > 0 {
			b.WriteByte(';')
		}
		fmt.Fprintf(&b, "%.6f,%.6f", p.Lng, p.Lat)
	}
	b.WriteString("?overview=")
	b.WriteString(overview)
	b.WriteString("&geometries=")
	b.WriteString(geometries)
	if opts.Tidy {
		b.WriteString("&tidy=true")
	}
	if gaps := strings.TrimSpace(opts.Gaps); gaps != "" {
		b.WriteString("&gaps=")
		b.WriteString(gaps)
	}
	if len(opts.Timestamps) == len(pts) {
		b.WriteString("&timestamps=")
		for i, ts := range opts.Timestamps {
			if i > 0 {
				b.WriteByte(';')
			}
			fmt.Fprintf(&b, "%d", ts.UTC().Unix())
		}
	}
	if len(opts.Radiuses) == len(pts) {
		b.WriteString("&radiuses=")
		for i, r := range opts.Radiuses {
			if i > 0 {
				b.WriteByte(';')
			}
			fmt.Fprintf(&b, "%.1f", r)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("routing: osrm status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed osrmMatchResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if strings.EqualFold(parsed.Code, "NoMatch") || len(parsed.Matchings) == 0 {
		return nil, fmt.Errorf("%w: code %q", ErrNoMatch, parsed.Code)
	}
	if !strings.EqualFold(parsed.Code, "Ok") {
		return nil, fmt.Errorf("routing: osrm code %q", parsed.Code)
	}

	out := &MatchResult{Code: parsed.Code}
	var confSum float64
	for _, m := range parsed.Matchings {
		out.DistanceM += m.Distance
		out.DurationS += m.Duration
		confSum += m.Confidence
		if overview == "false" || geometries != "geojson" {
			continue
		}
		for _, cxy := range m.Geometry.Coordinates {
			if len(cxy) < 2 {
				continue
			}
			out.Geometry = append(out.Geometry, LatLng{Lat: cxy[1], Lng: cxy[0]})
		}
	}
	out.Confidence = confSum / float64(len(parsed.Matchings))
	if overview != "false" && geometries == "geojson" && len(out.Geometry) < 2 {
		return nil, fmt.Errorf("routing: empty match geometry")
	}
	return out, nil
}

type osrmTableResp struct {
	Code      string      `json:"code"`
	Durations [][]*float64 `json:"durations"`
	Distances [][]*float64 `json:"distances"`
}

// Table calls OSRM /table/v1/{profile}/{coords}?annotations=duration,distance.
// Empty profile uses the client default. Requires at least two points.
func (c *OSRM) Table(ctx context.Context, profile string, pts []LatLng) (*TableResult, error) {
	if !c.Enabled() {
		return nil, ErrDisabled
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("routing: need at least 2 points")
	}
	if strings.TrimSpace(profile) == "" {
		profile = c.profile
	}

	var b strings.Builder
	b.WriteString(c.base)
	b.WriteString("/table/v1/")
	b.WriteString(profile)
	b.WriteByte('/')
	for i, p := range pts {
		if i > 0 {
			b.WriteByte(';')
		}
		fmt.Fprintf(&b, "%.6f,%.6f", p.Lng, p.Lat)
	}
	b.WriteString("?annotations=duration,distance")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("routing: osrm status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed osrmTableResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if strings.EqualFold(parsed.Code, "NoRoute") {
		return nil, fmt.Errorf("%w: code %q", ErrNoRoute, parsed.Code)
	}
	if !strings.EqualFold(parsed.Code, "Ok") {
		return nil, fmt.Errorf("routing: osrm code %q", parsed.Code)
	}
	n := len(pts)
	if len(parsed.Durations) != n {
		return nil, fmt.Errorf("routing: table duration rows %d want %d", len(parsed.Durations), n)
	}
	out := &TableResult{
		Durations: make([][]float64, n),
		Distances: make([][]float64, n),
		Code:      parsed.Code,
	}
	for i := 0; i < n; i++ {
		if len(parsed.Durations[i]) != n {
			return nil, fmt.Errorf("routing: table duration cols %d want %d", len(parsed.Durations[i]), n)
		}
		out.Durations[i] = make([]float64, n)
		out.Distances[i] = make([]float64, n)
		for j := 0; j < n; j++ {
			if parsed.Durations[i][j] == nil {
				out.Durations[i][j] = math.Inf(1)
			} else {
				out.Durations[i][j] = *parsed.Durations[i][j]
			}
			if len(parsed.Distances) == n && len(parsed.Distances[i]) == n && parsed.Distances[i][j] != nil {
				out.Distances[i][j] = *parsed.Distances[i][j]
			} else if math.IsInf(out.Durations[i][j], 1) {
				out.Distances[i][j] = math.Inf(1)
			}
		}
	}
	return out, nil
}

// Healthy soft-pings OSRM via /nearest. False on timeout, dial error, or 5xx.
// Never used to fail process readiness.
func (c *OSRM) Healthy(ctx context.Context) bool {
	if !c.Enabled() {
		return false
	}
	// Casablanca sample; NoRoute / Ok both mean the router is up.
	u := fmt.Sprintf("%s/nearest/v1/%s/%.6f,%.6f", c.base, c.profile, -7.5898, 33.5731)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	res, err := c.client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	return res.StatusCode < 500
}
