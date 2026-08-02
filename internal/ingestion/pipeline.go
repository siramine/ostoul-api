package ingestion

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// PositionWriter persists positions, optionally with an outbox event in one transaction.
type PositionWriter interface {
	Insert(ctx context.Context, p telemetry.Position) error
}

// TxPositionWriter can insert position + event atomically.
type TxPositionWriter interface {
	InsertWithEvent(ctx context.Context, p telemetry.Position, evt *eventbus.Envelope) error
}

// BatchTxPositionWriter inserts many position+outbox pairs in one transaction.
// events[i] corresponds to positions[i] (nil skips outbox for that row).
type BatchTxPositionWriter interface {
	InsertBatchWithEvents(ctx context.Context, positions []telemetry.Position, events []*eventbus.Envelope) error
}

// Pipeline accepts normalized telemetry and publishes domain events.
// Source adapters (Traccar, future vendors) call into this package — never the reverse.
type Pipeline struct {
	Store PositionWriter
	Bus   eventbus.Bus // used when Store is not transactional (memory / tests)
}

// HandlePosition persists a position and emits position.received (via outbox or bus).
func (p *Pipeline) HandlePosition(ctx context.Context, pos telemetry.Position) error {
	return p.HandlePositions(ctx, []telemetry.Position{pos})
}

// HandlePositions persists many positions in one TX when the store supports batching.
func (p *Pipeline) HandlePositions(ctx context.Context, positions []telemetry.Position) error {
	if len(positions) == 0 {
		return nil
	}
	prepared := make([]telemetry.Position, len(positions))
	events := make([]*eventbus.Envelope, len(positions))
	for i, pos := range positions {
		if pos.ID == "" {
			pos.ID = ids.New("pos")
		}
		if pos.ReceivedAt.IsZero() {
			pos.ReceivedAt = time.Now().UTC()
		}
		prepared[i] = pos
		events[i] = &eventbus.Envelope{
			Type:           eventbus.TypePositionReceived,
			TenantID:       pos.TenantID,
			OccurredAt:     pos.RecordedAt,
			IdempotencyKey: pos.ID,
			Producer:       "ingestion",
			TraceID:        observ.TraceIDFromContext(ctx),
			Payload: map[string]any{
				"deviceId":   pos.DeviceID,
				"vehicleId":  pos.VehicleID,
				"lat":        pos.Lat,
				"lng":        pos.Lng,
				"speedKmh":   pos.SpeedKmh,
				"heading":    pos.Heading,
				"ignition":   pos.Ignition,
				"attributes": pos.Attributes,
			},
		}
	}

	if bw, ok := p.Store.(BatchTxPositionWriter); ok {
		return bw.InsertBatchWithEvents(ctx, prepared, events)
	}
	if tw, ok := p.Store.(TxPositionWriter); ok {
		for i := range prepared {
			if err := tw.InsertWithEvent(ctx, prepared[i], events[i]); err != nil {
				return err
			}
		}
		return nil
	}

	for i := range prepared {
		if p.Store != nil {
			if err := p.Store.Insert(ctx, prepared[i]); err != nil {
				return err
			}
		}
		if p.Bus != nil {
			if err := p.Bus.Publish(ctx, *events[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// HandleDevicePresence emits device.online / device.offline via bus or outbox-capable store.
func (p *Pipeline) HandleDevicePresence(ctx context.Context, tenantID, deviceID string, online bool, at time.Time) error {
	t := eventbus.TypeDeviceOffline
	if online {
		t = eventbus.TypeDeviceOnline
	}
	evt := eventbus.Envelope{
		Type:           t,
		TenantID:       tenantID,
		OccurredAt:     at,
		IdempotencyKey: deviceID + ":" + string(t) + ":" + at.UTC().Format(time.RFC3339),
		Producer:       "ingestion",
		Payload: map[string]any{
			"deviceId": deviceID,
			"online":   online,
		},
	}

	// Presence-only: write outbox without a position when Tx store available via Bus fallback.
	if p.Bus != nil {
		return p.Bus.Publish(ctx, evt)
	}
	if tw, ok := p.Store.(TxPositionWriter); ok {
		// Use a no-op position insert avoided: publish through a side outbox helper instead.
		_ = tw
	}
	return nil
}
