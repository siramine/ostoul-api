package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

const ConsumerConstructionHours = "construction-hours"

// HoursService is the construction surface used by the worker.
type HoursService interface {
	TenantHasConstruction(ctx context.Context, tenantID string) (bool, error)
	AdvanceHours(ctx context.Context, tenantID, vehicleID string, at time.Time, canHours *float64, ignition bool) (construction.AdvanceResult, error)
}

// Worker advances construction hour ledgers on position.received (O13 CX1).
type Worker struct {
	Svc HoursService
	Log *slog.Logger
}

func (w *Worker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	if w.Svc == nil || evt.TenantID == "" {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	ok, err := w.Svc.TenantHasConstruction(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	attrs := attrsFromPayload(evt.Payload)
	canHours := telemetry.EngineHours(attrs)
	ignition := ignitionFromPayload(evt.Payload, attrs)
	_, err = w.Svc.AdvanceHours(ctx, evt.TenantID, vehicleID, at, canHours, ignition)
	return err
}

func ignitionFromPayload(payload, attrs map[string]any) bool {
	if payload != nil {
		if v, ok := payload["ignition"].(bool); ok {
			return v
		}
	}
	if on, ok := telemetry.AttrBool(attrs, "ignition", "ignitionOn", "io1"); ok {
		return on
	}
	return false
}

func attrsFromPayload(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	if raw, ok := payload["attributes"].(map[string]any); ok {
		return raw
	}
	out := map[string]any{}
	for _, k := range telemetry.AttrKeys(telemetry.ChannelEngineHours) {
		if v, ok := payload[k]; ok {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
