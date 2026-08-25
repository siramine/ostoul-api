package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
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
	Pool *pgxpool.Pool
	Svc  HoursService
	Log  *slog.Logger
	// ClaimIdempotency overrides outbox.ClaimIdempotency when set (tests).
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
	// Filter optionally caches tenant construction entitlement (TSO S7.2).
	Filter *verticalfilter.Gate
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
	// Pure entitlement filter before claim (TSO S4.1) — non-construction tenants
	// must not write processed_events on every position. S7.2 caches plan when Filter set.
	var ok bool
	var err error
	if w.Filter != nil {
		ok, err = w.Filter.TenantEntitled(ctx, evt.TenantID, billing.EntitlementConstruction)
	} else {
		ok, err = w.Svc.TenantHasConstruction(ctx, evt.TenantID)
	}
	if err != nil || !ok {
		return err
	}
	// Claim before AdvanceHours so Kafka redelivery cannot double-apply (S4.3).
	claimed, err := w.claim(ctx, ConsumerConstructionHours, evt.IdempotencyKey)
	if err != nil || !claimed {
		return err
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
