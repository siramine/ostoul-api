package worker

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/notifications"
	"github.com/ostoul/ostoul-api/internal/outbox"
)

const ConsumerNotifications = "notifications"

// NotificationWorker fans out in-app notices from domain events.
type NotificationWorker struct {
	Pool  *pgxpool.Pool
	Notif notifications.Service
}

func (w *NotificationWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeOverspeed, eventbus.TypeAlertCreated,
		eventbus.TypeGeofenceEntered, eventbus.TypeGeofenceExited, eventbus.TypeTripStarted:
	default:
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerNotifications, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	if w.Notif == nil {
		return nil
	}
	title, body, sourceID := describe(evt)
	return w.Notif.FanOut(ctx, evt.TenantID, title, body, string(evt.Type), sourceID)
}

func describe(evt eventbus.Envelope) (title, body, sourceID string) {
	sourceID, _ = evt.Payload["alertId"].(string)
	if sourceID == "" {
		sourceID, _ = evt.Payload["tripId"].(string)
	}
	if sourceID == "" {
		sourceID = evt.IdempotencyKey
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	switch evt.Type {
	case eventbus.TypeOverspeed:
		speed, _ := evt.Payload["speedKmh"].(float64)
		limit, _ := evt.Payload["limitKmh"].(float64)
		title = "Overspeed alert"
		body = fmt.Sprintf("Vehicle %s at %.0f km/h (limit %.0f)", vehicleID, speed, limit)
	case eventbus.TypeAlertCreated:
		title = "Alert"
		if t, _ := evt.Payload["type"].(string); t != "" {
			title = "Alert: " + t
		}
		body = fmt.Sprintf("Vehicle %s — %s", vehicleID, sourceID)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
			body = fmt.Sprintf("New alert for vehicle %s", vehicleID)
		}
	case eventbus.TypeGeofenceEntered:
		gf, _ := evt.Payload["geofenceId"].(string)
		title = "Geofence entered"
		body = fmt.Sprintf("Vehicle %s entered geofence %s", vehicleID, gf)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
		}
	case eventbus.TypeGeofenceExited:
		gf, _ := evt.Payload["geofenceId"].(string)
		title = "Geofence exited"
		body = fmt.Sprintf("Vehicle %s exited geofence %s", vehicleID, gf)
	case eventbus.TypeTripStarted:
		tripID, _ := evt.Payload["tripId"].(string)
		title = "Trip started"
		body = fmt.Sprintf("Vehicle %s started trip %s", vehicleID, tripID)
		sourceID = tripID
	default:
		title = string(evt.Type)
		body = vehicleID
	}
	return title, body, sourceID
}
