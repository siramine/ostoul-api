package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/trips"
	tripspg "github.com/ostoul/ostoul-api/internal/trips/postgres"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerTrips = "trips"

type TripWorker struct {
	Pool *pgxpool.Pool
	Repo *tripspg.TripRepo
	Bus  eventbus.Bus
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
	speed, _ := asFloat(evt.Payload["speedKmh"])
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
		return w.publish(ctx, eventbus.TypeTripEnded, tenantID, map[string]any{
			"tripId": active.ID, "vehicleId": vehicleID, "endedAt": now, "distanceKm": active.DistanceKm,
		}, active.ID+":ended")
	}
	return nil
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
