package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
)

const ConsumerETA = "dispatch-eta"

// ETAWorker updates stop ETAs from live positions and emits job.late.
type ETAWorker struct {
	Pool *pgxpool.Pool
	Svc  dispatch.Service
}

func (w *ETAWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerETA, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	if w.Svc == nil {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	lat, _ := asFloat(evt.Payload["lat"])
	lng, _ := asFloat(evt.Payload["lng"])
	speed, _ := asFloat(evt.Payload["speedKmh"])

	jobs, err := w.Svc.ActiveJobsByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	avgSpeed := speed
	if avgSpeed < 5 {
		_ = w.Pool.QueryRow(ctx, `
			SELECT COALESCE(AVG(speed_kmh), 0) FROM positions
			WHERE tenant_id=$1 AND vehicle_id=$2 AND recorded_at > now() - interval '1 hour'`,
			evt.TenantID, vehicleID).Scan(&avgSpeed)
	}
	if avgSpeed < 25 {
		avgSpeed = 25
	}

	for _, j := range jobs {
		var next *dispatch.Stop
		for i := range j.Stops {
			st := &j.Stops[i]
			if st.Status == dispatch.StopArrived {
				if st.WindowEnd != nil && time.Now().UTC().After(*st.WindowEnd) {
					_ = w.Svc.MarkStopLate(ctx, evt.TenantID, j.ID, st.ID)
				}
				continue
			}
			if st.Status == dispatch.StopPending || st.Status == dispatch.StopEnRoute {
				next = st
				break
			}
		}
		if next == nil {
			continue
		}
		if next.Lat != 0 || next.Lng != 0 {
			dist := dispatchpg.HaversineKm(lat, lng, next.Lat, next.Lng)
			hours := dist / avgSpeed
			eta := time.Now().UTC().Add(time.Duration(hours * float64(time.Hour)))
			_ = w.Svc.UpdateStopETA(ctx, evt.TenantID, next.ID, eta)
		}
		if next.WindowEnd != nil && time.Now().UTC().After(*next.WindowEnd) {
			_ = w.Svc.MarkStopLate(ctx, evt.TenantID, j.ID, next.ID)
		}
	}
	return nil
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
