package worker

import (
	"context"
	"encoding/json"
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
	Pool         *pgxpool.Pool
	Alerts       *alertspg.AlertRepo
	Bus          eventbus.Bus
	DefaultLimit float64
}

func (w *AlertWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypePositionReceived:
		return w.handleOverspeed(ctx, evt)
	case eventbus.TypeGeofenceEntered, eventbus.TypeGeofenceExited:
		return w.handleGeofence(ctx, evt)
	default:
		return nil
	}
}

func (w *AlertWorker) handleOverspeed(ctx context.Context, evt eventbus.Envelope) error {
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
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeOverspeed), map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "speedKmh": speed, "limitKmh": limit,
	})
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

func (w *AlertWorker) handleGeofence(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts, evt.IdempotencyKey+":alert")
	if err != nil || !ok {
		return err
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	geofenceID, _ := evt.Payload["geofenceId"].(string)
	if vehicleID == "" || geofenceID == "" {
		return nil
	}
	alertType := "geofence_exit"
	sev := alerts.SeverityInfo
	if evt.Type == eventbus.TypeGeofenceEntered {
		alertType = "geofence_enter"
	}
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  sev,
		Type:      alertType,
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId":    a.ID,
		"geofenceId": geofenceID,
		"vehicleId":  vehicleID,
		"at":         evt.OccurredAt,
	}
	return w.enqueueWebhooks(ctx, evt.TenantID, string(evt.Type), payload)
}

// enqueueWebhooks inserts pending webhook_deliveries for active subscriptions matching eventType.
// Delivery HTTP fan-out is I5; this is the durable hook.
func (w *AlertWorker) enqueueWebhooks(ctx context.Context, tenantID, eventType string, payload map[string]any) error {
	rows, err := w.Pool.Query(ctx, `
		SELECT id, events FROM webhooks
		WHERE tenant_id=$1 AND active=true`, tenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	raw, _ := json.Marshal(payload)
	for rows.Next() {
		var id, events string
		if err := rows.Scan(&id, &events); err != nil {
			return err
		}
		if !webhookSubscribes(events, eventType) {
			continue
		}
		_, err := w.Pool.Exec(ctx, `
			INSERT INTO webhook_deliveries (id, tenant_id, webhook_id, event_type, payload, status)
			VALUES ($1,$2,$3,$4,$5::jsonb,'pending')`,
			ids.New("whd"), tenantID, id, eventType, string(raw))
		if err != nil {
			return err
		}
	}
	return rows.Err()
}

func webhookSubscribes(eventsCSV, eventType string) bool {
	if eventsCSV == "" || eventsCSV == "*" {
		return true
	}
	start := 0
	for i := 0; i <= len(eventsCSV); i++ {
		if i == len(eventsCSV) || eventsCSV[i] == ',' {
			part := trimSpace(eventsCSV[start:i])
			if part == eventType || part == "*" {
				return true
			}
			start = i + 1
		}
	}
	return false
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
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
