package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/geofences"
	geopg "github.com/ostoul/ostoul-api/internal/geofences/postgres"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerGeofences = "geofences"

type GeofenceWorker struct {
	Pool *pgxpool.Pool
	Repo *geopg.GeofenceRepo
	Bus  eventbus.Bus
	// FenceCache TTL-caches ListActive per tenant (nil = no cache).
	FenceCache *ttlcache.Cache[[]geofences.Geofence]
	// TransitionUpsertOnly (OSTOUL_GEOFENCE_TRANSITION_UPSERT) skips vehicle_geofence_state
	// writes when inside is unchanged. Enter/exit events still fire on edges. Default off (D12).
	TransitionUpsertOnly bool
}

func (w *GeofenceWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	tenantID := evt.TenantID
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	// Stale / empty filters before claim (TSO S4.1) — under load most late
	// deliveries no-op without writing processed_events.
	if stale, err := w.isStalePosition(ctx, tenantID, vehicleID, evt.OccurredAt); err != nil {
		return err
	} else if stale {
		return nil
	}

	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerGeofences, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	lat, _ := asFloat(evt.Payload["lat"])
	lng, _ := asFloat(evt.Payload["lng"])
	fences, err := w.listActiveCached(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, g := range fences {
		inside := geofences.Contains(g, lat, lng)
		wasInside, err := w.getState(ctx, tenantID, vehicleID, g.ID)
		if err != nil {
			return err
		}
		upsert, edge := geofenceTick(wasInside, inside, w.TransitionUpsertOnly)
		if upsert {
			if err := w.setState(ctx, tenantID, vehicleID, g.ID, inside); err != nil {
				return err
			}
		}
		switch edge {
		case "entered":
			_ = w.recordEvent(ctx, tenantID, g.ID, vehicleID, "entered", evt.OccurredAt)
			_ = w.publish(ctx, eventbus.TypeGeofenceEntered, tenantID, map[string]any{
				"geofenceId": g.ID, "vehicleId": vehicleID, "at": evt.OccurredAt, "lat": lat, "lng": lng,
			}, evt.IdempotencyKey+":"+g.ID+":enter")
		case "exited":
			_ = w.recordEvent(ctx, tenantID, g.ID, vehicleID, "exited", evt.OccurredAt)
			_ = w.publish(ctx, eventbus.TypeGeofenceExited, tenantID, map[string]any{
				"geofenceId": g.ID, "vehicleId": vehicleID, "at": evt.OccurredAt, "lat": lat, "lng": lng,
			}, evt.IdempotencyKey+":"+g.ID+":exit")
		}
	}
	return nil
}

// geofenceTick decides whether to UPSERT state and which edge event to emit.
// When transitionOnly is false, always UPSERT (legacy). Events only on edges either way.
func geofenceTick(wasInside, inside, transitionOnly bool) (upsert bool, edge string) {
	changed := wasInside != inside
	if changed {
		if inside {
			edge = "entered"
		} else {
			edge = "exited"
		}
	}
	if transitionOnly {
		return changed, edge
	}
	return true, edge
}

func (w *GeofenceWorker) listActiveCached(ctx context.Context, tenantID string) ([]geofences.Geofence, error) {
	if w.FenceCache != nil {
		if fences, ok := w.FenceCache.Get(tenantID); ok {
			return fences, nil
		}
	}
	fences, err := w.Repo.ListActive(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if w.FenceCache != nil {
		w.FenceCache.Set(tenantID, fences)
	}
	return fences, nil
}

func (w *GeofenceWorker) isStalePosition(ctx context.Context, tenantID, vehicleID string, at time.Time) (bool, error) {
	return telemetry.IsStaleVsCurrentState(ctx, w.Pool, tenantID, vehicleID, at)
}

func (w *GeofenceWorker) getState(ctx context.Context, tenantID, vehicleID, geofenceID string) (bool, error) {
	var inside bool
	err := w.Pool.QueryRow(ctx, `
		SELECT inside FROM vehicle_geofence_state
		WHERE tenant_id=$1 AND vehicle_id=$2 AND geofence_id=$3`, tenantID, vehicleID, geofenceID).Scan(&inside)
	if err != nil {
		return false, nil
	}
	return inside, nil
}

func (w *GeofenceWorker) setState(ctx context.Context, tenantID, vehicleID, geofenceID string, inside bool) error {
	_, err := w.Pool.Exec(ctx, `
		INSERT INTO vehicle_geofence_state (tenant_id, vehicle_id, geofence_id, inside, updated_at)
		VALUES ($1,$2,$3,$4,now())
		ON CONFLICT (tenant_id, vehicle_id, geofence_id)
		DO UPDATE SET inside=EXCLUDED.inside, updated_at=now()`, tenantID, vehicleID, geofenceID, inside)
	return err
}

func (w *GeofenceWorker) recordEvent(ctx context.Context, tenantID, geofenceID, vehicleID, typ string, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	_, err := w.Pool.Exec(ctx, `
		INSERT INTO geofence_events (id, tenant_id, geofence_id, vehicle_id, event_type, occurred_at)
		VALUES ($1,$2,$3,$4,$5,$6)`, ids.New("gfe"), tenantID, geofenceID, vehicleID, typ, at)
	return err
}

func (w *GeofenceWorker) publish(ctx context.Context, t eventbus.Type, tenant string, payload map[string]any, key string) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: t, TenantID: tenant, OccurredAt: time.Now().UTC(),
		IdempotencyKey: key, Producer: ConsumerGeofences, Payload: payload,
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
