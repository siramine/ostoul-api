package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	vehiclespg "github.com/ostoul/ostoul-api/internal/vehicles/postgres"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerVehicleState = "vehicle-state"

// Worker derives vehicle_current_state from position and presence events.
type Worker struct {
	Pool  *pgxpool.Pool
	State *vehiclespg.StateStore
	Bus   eventbus.Bus
	// SkipPositionApply skips Kafka position.received handling when ingest dual-writes
	// vehicle_current_state (keeps presence + stale loop only).
	SkipPositionApply bool
}

func (w *Worker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypePositionReceived:
		// Live map dual-writes vehicle_current_state at ingest; skip Kafka position apply.
		if w.SkipPositionApply {
			return nil
		}
		return w.handlePosition(ctx, evt)
	case eventbus.TypeDeviceOnline, eventbus.TypeDeviceOffline:
		return w.handlePresence(ctx, evt)
	default:
		return nil
	}
}

func (w *Worker) handlePosition(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerVehicleState, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	deviceID, _ := evt.Payload["deviceId"].(string)
	lat, _ := asFloat(evt.Payload["lat"])
	lng, _ := asFloat(evt.Payload["lng"])
	speed, _ := asFloat(evt.Payload["speedKmh"])
	heading, _ := asFloat(evt.Payload["heading"])
	var ign *bool
	if v, ok := evt.Payload["ignition"].(*bool); ok {
		ign = v
	} else if v, ok := evt.Payload["ignition"].(bool); ok {
		ign = &v
	}
	prev, next, err := w.State.UpsertFromPosition(ctx, vehiclespg.PositionUpdate{
		VehicleID:  vehicleID,
		TenantID:   evt.TenantID,
		DeviceID:   deviceID,
		Lat:        lat,
		Lng:        lng,
		SpeedKmh:   speed,
		Heading:    heading,
		Ignition:   ign,
		Attributes: asAttrs(evt.Payload["attributes"]),
		OccurredAt: evt.OccurredAt,
	})
	if err != nil {
		return err
	}
	return w.publishChange(ctx, evt.TenantID, vehicleID, prev, next)
}

func (w *Worker) handlePresence(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerVehicleState, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	deviceID, _ := evt.Payload["deviceId"].(string)
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" && deviceID != "" {
		vehicleID, err = w.State.ResolveVehicleID(ctx, evt.TenantID, deviceID)
		if err != nil {
			return err
		}
	}
	if vehicleID == "" {
		return nil
	}
	online := evt.Type == eventbus.TypeDeviceOnline
	prev, next, err := w.State.UpsertPresence(ctx, evt.TenantID, vehicleID, online, evt.OccurredAt)
	if err != nil {
		return err
	}
	return w.publishChange(ctx, evt.TenantID, vehicleID, prev, next)
}

// RunStaleLoop periodically marks online vehicles stale when silent past stale_after.
func (w *Worker) RunStaleLoop(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 30 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_, _ = w.State.MarkStale(ctx)
			// Coalesce vehicles.status after ingest stopped mirroring every motion tick.
			_, _ = w.State.SyncVehicleStatus(ctx, 500)
		}
	}
}

func (w *Worker) publishChange(ctx context.Context, tenantID, vehicleID string, prev, next vehicles.Status) error {
	if w.Bus == nil || prev == next || next == "" {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           eventbus.TypeVehicleStateChanged,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: vehicleID + ":state:" + string(next) + ":" + time.Now().UTC().Format(time.RFC3339Nano),
		Producer:       ConsumerVehicleState,
		Payload: map[string]any{
			"vehicleId": vehicleID,
			"from":      string(prev),
			"to":        string(next),
		},
	})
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

func asAttrs(v any) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}
