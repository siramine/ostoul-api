package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
)

const ConsumerAnalytics = "analytics"

// AnalyticsWorker maintains daily rollups from trip and position events.
type AnalyticsWorker struct {
	Pool *pgxpool.Pool
}

func (w *AnalyticsWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeTripEnded:
		return w.handleTripEnded(ctx, evt)
	case eventbus.TypePositionReceived:
		return w.handlePosition(ctx, evt)
	default:
		return nil
	}
}

func (w *AnalyticsWorker) handleTripEnded(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAnalytics, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	distance, _ := asFloat(evt.Payload["distanceKm"])
	day := evt.OccurredAt.UTC()
	if day.IsZero() {
		day = time.Now().UTC()
	}
	if ended, ok := evt.Payload["endedAt"].(string); ok && ended != "" {
		if t, err := time.Parse(time.RFC3339, ended); err == nil {
			day = t.UTC()
		}
	}
	_, err = w.Pool.Exec(ctx, `
		INSERT INTO analytics_distance_day (tenant_id, day, distance_km, trip_count)
		VALUES ($1, $2::date, $3, 1)
		ON CONFLICT (tenant_id, day) DO UPDATE SET
			distance_km = analytics_distance_day.distance_km + EXCLUDED.distance_km,
			trip_count = analytics_distance_day.trip_count + 1`,
		evt.TenantID, day.Format("2006-01-02"), distance)
	return err
}

func (w *AnalyticsWorker) handlePosition(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAnalytics, "pos:"+evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	day := evt.OccurredAt.UTC()
	if day.IsZero() {
		day = time.Now().UTC()
	}
	_, err = w.Pool.Exec(ctx, `
		INSERT INTO analytics_position_day (tenant_id, day, samples)
		VALUES ($1, $2::date, 1)
		ON CONFLICT (tenant_id, day) DO UPDATE SET
			samples = analytics_position_day.samples + 1`,
		evt.TenantID, day.Format("2006-01-02"))
	return err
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
