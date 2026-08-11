package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/immobilize"
	immobilizepg "github.com/ostoul/ostoul-api/internal/immobilize/postgres"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerImmobilize = "immobilize"

// Worker sends live Traccar engineStop / engineResume commands (R5).
type Worker struct {
	Pool     *pgxpool.Pool
	Svc      *immobilizepg.Service
	Commands devices.CommandPort
	Alerts   *alertspg.AlertRepo
	Bus      eventbus.Bus
	Log      *slog.Logger
}

func (w *Worker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeImmobilizeApproved:
		return w.handleApproved(ctx, evt)
	case eventbus.TypeImmobilizeRestoreRequested:
		return w.handleRestore(ctx, evt)
	default:
		return nil
	}
}

func (w *Worker) handleApproved(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerImmobilize, evt.IdempotencyKey+":engineStop")
	if err != nil || !ok {
		return err
	}
	requestID, _ := evt.Payload["requestId"].(string)
	if requestID == "" || w.Svc == nil {
		return nil
	}
	req, err := w.Svc.GetRequest(ctx, evt.TenantID, requestID)
	if err != nil || req.Status != immobilize.StatusApproved {
		return err
	}
	cmdID, sendErr := w.send(ctx, evt.TenantID, req.VehicleID, immobilize.CommandEngineStop)
	if sendErr != nil {
		if w.Log != nil {
			w.Log.Warn("immobilize engineStop failed",
				"requestId", requestID, "tenantId", evt.TenantID, "err", sendErr)
		}
		_, failErr := w.Svc.MarkFailed(ctx, evt.TenantID, requestID, sendErr.Error(), cmdID)
		if failErr != nil {
			return failErr
		}
		return w.emitFailedAlert(ctx, evt.TenantID, req, sendErr.Error())
	}
	if w.Log != nil {
		w.Log.Info("immobilize engineStop acked",
			"requestId", requestID, "tenantId", evt.TenantID, "commandId", cmdID)
	}
	_, err = w.Svc.MarkAcked(ctx, evt.TenantID, requestID, cmdID)
	return err
}

func (w *Worker) handleRestore(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerImmobilize, evt.IdempotencyKey+":engineResume")
	if err != nil || !ok {
		return err
	}
	requestID, _ := evt.Payload["requestId"].(string)
	if requestID == "" || w.Svc == nil {
		return nil
	}
	req, err := w.Svc.GetRequest(ctx, evt.TenantID, requestID)
	if err != nil || req.Status != immobilize.StatusRestorePending {
		return err
	}
	cmdID, sendErr := w.send(ctx, evt.TenantID, req.VehicleID, immobilize.CommandEngineResume)
	if sendErr != nil {
		if w.Log != nil {
			w.Log.Warn("immobilize engineResume failed",
				"requestId", requestID, "tenantId", evt.TenantID, "err", sendErr)
		}
		_, failErr := w.Svc.MarkFailed(ctx, evt.TenantID, requestID, sendErr.Error(), cmdID)
		if failErr != nil {
			return failErr
		}
		return w.emitFailedAlert(ctx, evt.TenantID, req, sendErr.Error())
	}
	if w.Log != nil {
		w.Log.Info("immobilize engineResume restored",
			"requestId", requestID, "tenantId", evt.TenantID, "commandId", cmdID)
	}
	_, err = w.Svc.MarkRestored(ctx, evt.TenantID, requestID, cmdID)
	return err
}

func (w *Worker) send(ctx context.Context, tenantID, vehicleID, commandType string) (string, error) {
	if w.Commands == nil {
		return "", fmt.Errorf("traccar command port not configured")
	}
	deviceID, err := w.Svc.DeviceIDForVehicle(ctx, tenantID, vehicleID)
	if err != nil {
		return "", err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return w.Commands.Send(cmdCtx, deviceID, commandType, nil)
}

func (w *Worker) emitFailedAlert(ctx context.Context, tenantID string, req immobilize.Request, errMsg string) error {
	if w.Alerts == nil {
		return nil
	}
	al, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  tenantID,
		Severity:  alerts.SeverityCritical,
		Type:      "immobilize_failed",
		VehicleID: req.VehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if w.Bus != nil {
		_ = w.Bus.Publish(ctx, eventbus.Envelope{
			ID: ids.New("evt"), Type: eventbus.TypeAlertCreated, TenantID: tenantID,
			OccurredAt: time.Now().UTC(), IdempotencyKey: "immobilize_failed:" + req.ID + ":" + al.ID,
			Producer: ConsumerImmobilize, Payload: map[string]any{
				"alertId": al.ID, "type": "immobilize_failed", "vehicleId": req.VehicleID,
				"requestId": req.ID, "error": errMsg,
			},
		})
	}
	return nil
}
