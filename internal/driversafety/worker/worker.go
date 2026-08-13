package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/driversafety"
	driversafetypg "github.com/ostoul/ostoul-api/internal/driversafety/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
)

const ConsumerDriverSafety = "driver-safety"

// ScoringWorker recounts daily driver scores from scored alerts.
type ScoringWorker struct {
	Pool *pgxpool.Pool
	Svc  *driversafetypg.Service
	Log  *slog.Logger
}

func (w *ScoringWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeAlertCreated, eventbus.TypeOverspeed:
	default:
		return nil
	}
	alertType, _ := evt.Payload["type"].(string)
	if evt.Type == eventbus.TypeOverspeed {
		alertType = driversafety.AlertOverspeed
	}
	if !driversafety.IsScoredAlertType(alertType) {
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerDriverSafety, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	return w.recomputeFromEvent(ctx, evt)
}

func (w *ScoringWorker) recomputeFromEvent(ctx context.Context, evt eventbus.Envelope) error {
	if w.Svc == nil {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	alertID, _ := evt.Payload["alertId"].(string)
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	driverID, err := w.Svc.ResolveDriverForVehicle(ctx, evt.TenantID, vehicleID, at)
	if err != nil || driverID == "" {
		return err
	}
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	os, harsh, idle, err := w.Svc.CountScoredAlertsForDriver(ctx, evt.TenantID, driverID, day)
	if err != nil {
		return err
	}
	_, err = w.Svc.UpsertDailyScore(ctx, evt.TenantID, driverID, day, os, harsh, idle, alertID)
	return err
}

// RunNightlyReconcile recomputes the previous UTC day on a ticker (best-effort).
func (w *ScoringWorker) RunNightlyReconcile(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = time.Hour
	}
	t := time.NewTicker(every)
	defer t.Stop()
	var lastDay string
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			now = now.UTC()
			// Run shortly after 01:00 UTC once per prior day.
			if now.Hour() < 1 {
				continue
			}
			prior := now.AddDate(0, 0, -1)
			dayKey := prior.Format("2006-01-02")
			if dayKey == lastDay {
				continue
			}
			if err := w.ReconcileDay(ctx, prior); err != nil {
				if w.Log != nil {
					w.Log.Error("driver-safety reconcile", "day", dayKey, "err", err)
				}
				continue
			}
			lastDay = dayKey
			if w.Log != nil {
				w.Log.Info("driver-safety reconcile ok", "day", dayKey)
			}
		}
	}
}

// ReconcileDay recounts all attributed drivers for a UTC calendar day.
func (w *ScoringWorker) ReconcileDay(ctx context.Context, day time.Time) error {
	if w.Svc == nil {
		return nil
	}
	pairs, err := w.Svc.ListDriverDaysWithScoredAlerts(ctx, day)
	if err != nil {
		return err
	}
	dayUTC := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	for _, p := range pairs {
		tenantID, driverID := p[0], p[1]
		os, harsh, idle, err := w.Svc.CountScoredAlertsForDriver(ctx, tenantID, driverID, dayUTC)
		if err != nil {
			return err
		}
		if _, err := w.Svc.UpsertDailyScore(ctx, tenantID, driverID, dayUTC, os, harsh, idle, ""); err != nil {
			return err
		}
	}
	return nil
}
