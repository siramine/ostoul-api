package worker

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerConstructionMaintenance = "construction-maintenance"

// HourHookService evaluates hour-based maintenance schedules (O13 CX3).
type HourHookService interface {
	TenantHasMaintenanceDepth(ctx context.Context, tenantID string) (bool, error)
	EvaluateHourThresholds(ctx context.Context, tenantID, vehicleID string, hours float64) ([]maintenance.HourThresholdResult, error)
}

// AlertCreator creates alerts when hour thresholds fire.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// Worker materializes maintenance WOs from construction.hours_updated.
type Worker struct {
	Pool             *pgxpool.Pool
	Svc              HourHookService
	Alerts           AlertCreator
	Bus              eventbus.Bus
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
}

func (w *Worker) claim(ctx context.Context, consumer, key string) (bool, error) {
	if w.ClaimIdempotency != nil {
		return w.ClaimIdempotency(ctx, consumer, key)
	}
	if w.Pool == nil {
		return true, nil
	}
	return outbox.ClaimIdempotency(ctx, w.Pool, consumer, key)
}

func (w *Worker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypeConstructionHoursUpdated {
		return nil
	}
	if w.Svc == nil || evt.TenantID == "" {
		return nil
	}
	entitled, err := w.Svc.TenantHasMaintenanceDepth(ctx, evt.TenantID)
	if err != nil || !entitled {
		return err
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	hours, ok := asFloat(evt.Payload["hours"])
	if !ok || hours < 0 {
		return nil
	}
	okClaim, err := w.claim(ctx, ConsumerConstructionMaintenance, evt.IdempotencyKey+":cx3.maint")
	if err != nil || !okClaim {
		return err
	}
	results, err := w.Svc.EvaluateHourThresholds(ctx, evt.TenantID, vehicleID, hours)
	if err != nil {
		return err
	}
	for _, r := range results {
		if w.Alerts != nil {
			al, err := w.Alerts.Create(ctx, alerts.Alert{
				TenantID:  evt.TenantID,
				Severity:  alerts.SeverityWarning,
				Type:      "maintenance_hours_due",
				VehicleID: vehicleID,
				Status:    alerts.StatusActive,
			})
			if err != nil {
				if w.Log != nil {
					w.Log.Warn("cx3 alert", "err", err, "vehicleId", vehicleID)
				}
			} else if w.Bus != nil {
				_ = w.Bus.Publish(ctx, eventbus.Envelope{
					ID: ids.New("evt"), Type: eventbus.TypeAlertCreated, TenantID: evt.TenantID,
					OccurredAt: evt.OccurredAt, IdempotencyKey: al.ID + ":cx3.maint",
					Producer: ConsumerConstructionMaintenance,
					Payload: map[string]any{
						"alertId": al.ID, "type": "maintenance_hours_due", "vehicleId": vehicleID,
						"workOrderId": r.WorkOrderID, "templateId": r.TemplateID, "scheduleId": r.ScheduleID,
						"hours": r.Hours, "dueHours": r.DueHours,
					},
				})
			}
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
