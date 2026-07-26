package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerAlerts = "alerts"

type AlertWorker struct {
	Pool           *pgxpool.Pool
	Alerts         *alertspg.AlertRepo
	Bus            eventbus.Bus
	DefaultLimit   float64
}

func (w *AlertWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	speed, ok := asFloat(evt.Payload["speedKmh"])
	if !ok {
		return nil
	}
	limit := w.DefaultLimit
	if limit <= 0 {
		limit = 120
	}
	_ = w.Pool.QueryRow(ctx, `
		SELECT threshold FROM alert_rules
		WHERE tenant_id=$1 AND rule_type='overspeed' AND active=true
		ORDER BY threshold ASC LIMIT 1`, evt.TenantID).Scan(&limit)

	if speed <= limit {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityWarning,
		Type:      "overspeed",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: eventbus.TypeOverspeed, TenantID: evt.TenantID,
		OccurredAt: time.Now().UTC(), IdempotencyKey: a.ID, Producer: ConsumerAlerts,
		Payload: map[string]any{
			"alertId": a.ID, "vehicleId": vehicleID, "speedKmh": speed, "limitKmh": limit,
		},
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
