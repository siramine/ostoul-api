package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/trips"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	"github.com/ostoul/ostoul-api/pkg/geo"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerTrips = "trips"

type TripWorker struct {
	Pool *pgxpool.Pool
	Repo *tripspg.TripRepo
	Bus  eventbus.Bus
	// Routing is optional OSRM client. On trip complete, best-effort Match persists
	// matched_geometry / matched_distance_km and rewrites distance_km (R3b).
	// Never blocks ingest; Match failure keeps GPS haversine distance_km.
	Routing routing.Client
}

func (w *TripWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerTrips, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	tenantID := evt.TenantID
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	if stale, err := w.isStalePosition(ctx, tenantID, vehicleID, evt.OccurredAt); err != nil {
		return err
	} else if stale {
		return nil
	}
	speed, _ := asFloat(evt.Payload["speedKmh"])
	lat, hasLat := asFloat(evt.Payload["lat"])
	lng, hasLng := asFloat(evt.Payload["lng"])
	moving := speed > 5
	ignition := false
	if v, ok := evt.Payload["ignition"].(*bool); ok && v != nil {
		ignition = *v
	} else if v, ok := evt.Payload["ignition"].(bool); ok {
		ignition = v
	} else {
		ignition = moving
	}

	active, err := w.Repo.GetActive(ctx, tenantID, vehicleID)
	if err != nil {
		// no active trip
		if moving || ignition {
			t, err := w.Repo.Create(ctx, trips.Trip{
				TenantID:  tenantID,
				VehicleID: vehicleID,
				Status:    trips.StatusActive,
				StartedAt: evt.OccurredAt,
			})
			if err != nil {
				return err
			}
			return w.publish(ctx, eventbus.TypeTripStarted, tenantID, map[string]any{
				"tripId": t.ID, "vehicleId": vehicleID, "startedAt": t.StartedAt,
			}, t.ID+":started")
		}
		return nil
	}

	if hasLat && hasLng {
		if delta, ok := w.deltaFromPrevious(ctx, tenantID, vehicleID, evt.OccurredAt, lat, lng); ok {
			active.DistanceKm += delta
			if _, err := w.Repo.Update(ctx, active); err != nil {
				return err
			}
		}
	}

	if !moving && !ignition {
		now := evt.OccurredAt
		if now.IsZero() {
			now = time.Now().UTC()
		}
		active.Status = trips.StatusCompleted
		active.EndedAt = &now
		if _, err := w.Repo.Update(ctx, active); err != nil {
			return err
		}

		distanceNote := "gps_haversine (not traffic; OSRM match optional via GET /trips/{id}/route?matched=1)"
		distanceSource := "gps_haversine"
		if matchedKm, ok := w.persistMatchOnComplete(ctx, active); ok {
			active.DistanceKm = matchedKm
			distanceNote = "osrm_match (free-flow OSM; not traffic-aware)"
			distanceSource = "osrm_match"
		}

		return w.publish(ctx, eventbus.TypeTripEnded, tenantID, map[string]any{
			"tripId": active.ID, "vehicleId": vehicleID, "endedAt": now, "distanceKm": active.DistanceKm,
			"distanceSource": distanceSource,
			"distanceNote":   distanceNote,
		}, active.ID+":ended")
	}
	return nil
}

// persistMatchOnComplete runs OSRM Match once at trip finalize and stores geometry.
// Returns matched km and true on success. Never fails the trip complete path.
func (w *TripWorker) persistMatchOnComplete(ctx context.Context, t trips.Trip) (float64, bool) {
	if w == nil || w.Repo == nil || !routing.Enabled(w.Routing) || t.EndedAt == nil {
		return 0, false
	}
	points, err := w.loadRoutePoints(ctx, t)
	if err != nil || len(points) < 2 {
		return 0, false
	}
	res, err := trips.MatchTrace(ctx, w.Routing, points)
	if err != nil || res == nil {
		return 0, false
	}
	geom := trips.GeometryLngLat(res)
	if len(geom) < 2 {
		return 0, false
	}
	matchedKm := res.DistanceM / 1000
	if err := w.Repo.SaveMatch(ctx, t.TenantID, t.ID, matchedKm, geom); err != nil {
		return 0, false
	}
	return matchedKm, true
}

func (w *TripWorker) loadRoutePoints(ctx context.Context, t trips.Trip) ([]trips.RoutePoint, error) {
	if w.Pool == nil {
		return nil, nil
	}
	ended := *t.EndedAt
	rows, err := w.Pool.Query(ctx, `
		SELECT lat, lng, recorded_at FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND recorded_at >= $3 AND recorded_at <= $4
		ORDER BY recorded_at ASC`,
		t.TenantID, t.VehicleID, t.StartedAt, ended)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]trips.RoutePoint, 0)
	for rows.Next() {
		var p trips.RoutePoint
		if err := rows.Scan(&p.Lat, &p.Lng, &p.T); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// isStalePosition skips trip mutations when a newer fix already exists for the vehicle.
func (w *TripWorker) isStalePosition(ctx context.Context, tenantID, vehicleID string, at time.Time) (bool, error) {
	return telemetry.IsStaleVsCurrentState(ctx, w.Pool, tenantID, vehicleID, at)
}

// deltaFromPrevious returns haversine km from the prior position strictly before at.
func (w *TripWorker) deltaFromPrevious(ctx context.Context, tenantID, vehicleID string, at time.Time, lat, lng float64) (float64, bool) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var prevLat, prevLng float64
	err := w.Pool.QueryRow(ctx, `
		SELECT lat, lng FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND recorded_at < $3
		ORDER BY recorded_at DESC LIMIT 1`, tenantID, vehicleID, at).Scan(&prevLat, &prevLng)
	if err != nil {
		return 0, false
	}
	d := geo.HaversineKm(prevLat, prevLng, lat, lng)
	// Ignore GPS jumps larger than 50 km between consecutive points.
	if d <= 0 || d > 50 {
		return 0, false
	}
	return d, true
}

func (w *TripWorker) publish(ctx context.Context, t eventbus.Type, tenant string, payload map[string]any, key string) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: t, TenantID: tenant, OccurredAt: time.Now().UTC(),
		IdempotencyKey: key, Producer: ConsumerTrips, Payload: payload,
	})
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}
