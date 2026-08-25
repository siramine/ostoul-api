package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/trips"
)

// Playback builds trip route / events / series from positions and related tables.
type Playback struct {
	Pool      *pgxpool.Pool
	Positions telemetry.Store
	// HotWindow is the full-resolution history window (TSO S6 / S6.5). Zero → 7d.
	HotWindow time.Duration
}

func (p *Playback) Route(ctx context.Context, tenantID string, t trips.Trip) (trips.Route, error) {
	if trips.PreferMatchedPlayback(t, p.HotWindow) {
		route := trips.Route{TripID: t.ID, Points: trips.RoutePointsFromMatch(t)}
		trips.ApplyStoredMatch(&route, t)
		return route, nil
	}
	hist, err := p.history(ctx, tenantID, t)
	if err != nil {
		return trips.Route{}, err
	}
	pts := make([]trips.RoutePoint, 0, len(hist))
	for _, pos := range hist {
		pts = append(pts, trips.RoutePoint{Lat: pos.Lat, Lng: pos.Lng, T: pos.RecordedAt})
	}
	return trips.Route{TripID: t.ID, Points: pts}, nil
}

func (p *Playback) Series(ctx context.Context, tenantID string, t trips.Trip) (trips.Series, error) {
	hist, err := p.history(ctx, tenantID, t)
	if err != nil {
		return trips.Series{}, err
	}
	speed := make([]float64, 0, len(hist))
	fuel := make([]float64, 0, len(hist))
	for _, pos := range hist {
		speed = append(speed, pos.SpeedKmh)
		f, ok := telemetry.AttrFloat(pos.Attributes, "fuel", "fuelLevel")
		if !ok {
			f = 0
		}
		fuel = append(fuel, f)
	}
	return trips.Series{Speed: speed, Fuel: fuel}, nil
}

func (p *Playback) Events(ctx context.Context, tenantID string, t trips.Trip) ([]trips.Event, error) {
	hist, err := p.history(ctx, tenantID, t)
	if err != nil {
		return nil, err
	}
	var startLat, startLng, endLat, endLng *float64
	if len(hist) > 0 {
		slat, slng := hist[0].Lat, hist[0].Lng
		elat, elng := hist[len(hist)-1].Lat, hist[len(hist)-1].Lng
		startLat, startLng = &slat, &slng
		endLat, endLng = &elat, &elng
	}
	events := []trips.Event{{
		Type: "trip_started", At: t.StartedAt, Label: "Trip started",
		Lat: startLat, Lng: startLng,
	}}

	ended := time.Now().UTC()
	if t.EndedAt != nil {
		ended = *t.EndedAt
	}

	if p.Pool != nil {
		rows, err := p.Pool.Query(ctx, `
			SELECT event_type, occurred_at FROM geofence_events
			WHERE tenant_id=$1 AND vehicle_id=$2
			  AND occurred_at >= $3 AND occurred_at <= $4
			ORDER BY occurred_at ASC`, tenantID, t.VehicleID, t.StartedAt, ended)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var et string
				var at time.Time
				if err := rows.Scan(&et, &at); err != nil {
					return nil, err
				}
				label := "Geofence " + et
				glat, glng := nearestCoords(hist, at)
				events = append(events, trips.Event{Type: "geofence_" + et, At: at, Label: label, Lat: glat, Lng: glng})
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
		}

		arows, err := p.Pool.Query(ctx, `
			SELECT type, created_at, lat, lng FROM alerts
			WHERE tenant_id=$1 AND vehicle_id=$2
			  AND created_at >= $3 AND created_at <= $4
			ORDER BY created_at ASC`, tenantID, t.VehicleID, t.StartedAt, ended)
		if err == nil {
			defer arows.Close()
			for arows.Next() {
				var typ string
				var at time.Time
				var lat, lng *float64
				if err := arows.Scan(&typ, &at, &lat, &lng); err != nil {
					return nil, err
				}
				if lat == nil || lng == nil {
					lat, lng = nearestCoords(hist, at)
				}
				events = append(events, trips.Event{Type: typ, At: at, Label: humanizeEventLabel(typ), Lat: lat, Lng: lng})
			}
			if err := arows.Err(); err != nil {
				return nil, err
			}
		}

		frows, err := p.Pool.Query(ctx, `
			SELECT liters, cost_mad, COALESCE(notes,''), logged_at, COALESCE(job_id,'')
			FROM fuel_logs
			WHERE tenant_id=$1 AND vehicle_id=$2
			  AND logged_at >= $3 AND logged_at <= $4
			ORDER BY logged_at ASC`, tenantID, t.VehicleID, t.StartedAt, ended)
		if err == nil {
			defer frows.Close()
			for frows.Next() {
				var liters, cost float64
				var notes, jobID string
				var at time.Time
				if err := frows.Scan(&liters, &cost, &notes, &at, &jobID); err != nil {
					return nil, err
				}
				label := formatFuelLabel(liters, cost, notes)
				events = append(events, trips.Event{Type: "fuel.logged", At: at, Label: label})
			}
			if err := frows.Err(); err != nil {
				return nil, err
			}
		}

		jrows, err := p.Pool.Query(ctx, `
			SELECT e.type, e.at, COALESCE(j.reference, e.job_id), COALESCE(e.stop_id,'')
			FROM job_events e
			JOIN jobs j ON j.id = e.job_id AND j.tenant_id = e.tenant_id
			WHERE e.tenant_id=$1 AND j.vehicle_id=$2
			  AND e.at >= $3 AND e.at <= $4
			ORDER BY e.at ASC`, tenantID, t.VehicleID, t.StartedAt, ended)
		if err == nil {
			defer jrows.Close()
			for jrows.Next() {
				var typ, ref, stopID string
				var at time.Time
				if err := jrows.Scan(&typ, &at, &ref, &stopID); err != nil {
					return nil, err
				}
				events = append(events, trips.Event{
					Type:  typ,
					At:    at,
					Label: humanizeJobEvent(typ, ref, stopID),
				})
			}
			if err := jrows.Err(); err != nil {
				return nil, err
			}
		}
	}

	if t.EndedAt != nil {
		events = append(events, trips.Event{
			Type: "trip_ended", At: *t.EndedAt, Label: "Trip ended",
			Lat: endLat, Lng: endLng,
		})
	}

	sortEvents(events)
	return events, nil
}

func (p *Playback) Enrich(ctx context.Context, tenantID string, t *trips.Trip) {
	p.EnrichLight(ctx, tenantID, t)
	p.enrichFromHistory(ctx, tenantID, t)
}

// EnrichLight fills plate/driver/duration without scanning position history.
func (p *Playback) EnrichLight(ctx context.Context, tenantID string, t *trips.Trip) {
	if t == nil {
		return
	}
	end := time.Now().UTC()
	if t.EndedAt != nil {
		end = *t.EndedAt
	}
	t.Duration = trips.FormatDuration(end.Sub(t.StartedAt))

	if p.Pool != nil {
		_ = p.Pool.QueryRow(ctx, `
			SELECT COALESCE(v.plate, $2), COALESCE(d.name, ''),
			       COALESCE((
			         SELECT p.attributes->>'city' FROM positions p
			         WHERE p.tenant_id=$1 AND p.vehicle_id=$2 AND p.recorded_at >= $4
			         ORDER BY p.recorded_at ASC LIMIT 1
			       ), ''),
			       COALESCE((
			         SELECT p.attributes->>'city' FROM positions p
			         WHERE p.tenant_id=$1 AND p.vehicle_id=$2 AND p.recorded_at >= $4
			           AND ($5::timestamptz IS NULL OR p.recorded_at <= $5)
			         ORDER BY p.recorded_at DESC LIMIT 1
			       ), '')
			FROM vehicles v
			LEFT JOIN drivers d ON d.id = COALESCE(NULLIF($3,''), v.driver_id) AND d.tenant_id = v.tenant_id
			WHERE v.tenant_id=$1 AND v.id=$2`,
			tenantID, t.VehicleID, t.DriverID, t.StartedAt, t.EndedAt).Scan(&t.Plate, &t.DriverName, &t.From, &t.To)
		if t.Plate == "" {
			t.Plate = t.VehicleID
		}
		if t.From == "" {
			t.From = "—"
		}
		if t.To == "" {
			t.To = t.From
		}

		var harsh int
		_ = p.Pool.QueryRow(ctx, `
			SELECT count(*) FROM alerts
			WHERE tenant_id=$1 AND vehicle_id=$2
			  AND created_at >= $3 AND created_at <= $4
			  AND type ILIKE '%harsh%'`,
			tenantID, t.VehicleID, t.StartedAt, end).Scan(&harsh)
		t.HarshEvents = harsh
	}
}

func (p *Playback) enrichFromHistory(ctx context.Context, tenantID string, t *trips.Trip) {
	if t == nil {
		return
	}
	end := time.Now().UTC()
	if t.EndedAt != nil {
		end = *t.EndedAt
	}
	hist, err := p.history(ctx, tenantID, *t)
	if err != nil || len(hist) == 0 {
		return
	}
	var maxSpeed, sumSpeed float64
	var idle int
	var fuelStart, fuelEnd float64
	var hasFuel bool
	for i, pos := range hist {
		if pos.SpeedKmh > maxSpeed {
			maxSpeed = pos.SpeedKmh
		}
		sumSpeed += pos.SpeedKmh
		if pos.SpeedKmh < 3 {
			idle++
		}
		if f, ok := telemetry.AttrFloat(pos.Attributes, "fuel", "fuelLevel"); ok {
			if !hasFuel {
				fuelStart = f
				hasFuel = true
			}
			fuelEnd = f
		}
		if i == 0 {
			if city, ok := telemetry.AttrString(pos.Attributes, "city", "address.city"); ok {
				t.From = city
			}
		}
		if i == len(hist)-1 {
			if city, ok := telemetry.AttrString(pos.Attributes, "city", "address.city"); ok {
				t.To = city
			}
		}
	}
	t.MaxSpeedKmh = maxSpeed
	t.AvgSpeedKmh = sumSpeed / float64(len(hist))
	spanMin := end.Sub(t.StartedAt).Minutes()
	if spanMin > 0 && len(hist) > 1 {
		t.IdleMinutes = (float64(idle) / float64(len(hist))) * spanMin
	}
	if hasFuel && fuelStart >= fuelEnd {
		t.FuelUsedL = fuelStart - fuelEnd
	}
	if t.From == "" {
		t.From = "—"
	}
	if t.To == "" {
		t.To = t.From
	}
}

func (p *Playback) history(ctx context.Context, tenantID string, t trips.Trip) ([]telemetry.Position, error) {
	if p.Positions == nil {
		return nil, nil
	}
	to := time.Now().UTC()
	if t.EndedAt != nil {
		to = *t.EndedAt
	}
	return p.Positions.History(ctx, tenantID, t.VehicleID, t.StartedAt, to)
}

func sortEvents(events []trips.Event) {
	for i := 1; i < len(events); i++ {
		j := i
		for j > 0 && events[j].At.Before(events[j-1].At) {
			events[j], events[j-1] = events[j-1], events[j]
			j--
		}
	}
}

// nearestCoords returns the trip breadcrumb closest in time to at (nil if hist empty).
func nearestCoords(hist []telemetry.Position, at time.Time) (*float64, *float64) {
	if len(hist) == 0 {
		return nil, nil
	}
	best := 0
	bestAbs := absDuration(hist[0].RecordedAt.Sub(at))
	for i := 1; i < len(hist); i++ {
		d := absDuration(hist[i].RecordedAt.Sub(at))
		if d < bestAbs {
			best = i
			bestAbs = d
			continue
		}
		if hist[i].RecordedAt.After(at) {
			break
		}
	}
	lat, lng := hist[best].Lat, hist[best].Lng
	return &lat, &lng
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func humanizeEventLabel(typ string) string {
	t := strings.TrimSpace(typ)
	if t == "" {
		return "Alert"
	}
	switch strings.ToLower(t) {
	case "overspeed":
		return "Overspeed alert"
	case "idle_timeout", "idle":
		return "Idle timeout"
	case "harsh_braking", "harsh":
		return "Harsh braking"
	case "offline":
		return "Vehicle offline"
	default:
		return strings.ReplaceAll(t, "_", " ")
	}
}

func formatFuelLabel(liters, cost float64, notes string) string {
	label := fmt.Sprintf("Fuel refill · %.1f L", liters)
	if cost > 0 {
		label += fmt.Sprintf(" · %.0f MAD", cost)
	}
	if notes = strings.TrimSpace(notes); notes != "" {
		label += " · " + notes
	}
	return label
}

func humanizeJobEvent(typ, ref, stopID string) string {
	var base string
	switch typ {
	case "job.created":
		base = "Job created"
	case "job.assigned":
		base = "Job assigned"
	case "job.status_changed":
		base = "Job status changed"
	case "job.late":
		base = "Job stop late"
	case "stop.arrived":
		base = "Arrived at stop"
	case "stop.completed":
		base = "Stop completed"
	case "stop.skipped":
		base = "Stop skipped"
	case "pod.submitted":
		base = "Proof of delivery"
	default:
		base = strings.ReplaceAll(typ, ".", " · ")
	}
	if ref != "" {
		base += " · " + ref
	}
	if stopID != "" && (strings.HasPrefix(typ, "stop.") || typ == "pod.submitted" || typ == "job.late") {
		base += " (" + stopID + ")"
	}
	return base
}
