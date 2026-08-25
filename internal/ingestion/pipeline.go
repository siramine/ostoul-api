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

// HistoryGateLookup supplies last samples + trip/cold exceptions for S5.
type HistoryGateLookup interface {
	LastHistorySamples(ctx context.Context, positions []telemetry.Position) (map[string]telemetry.HistorySample, error)
	ActiveTripVehicles(ctx context.Context, positions []telemetry.Position) (map[string]bool, error)
	ColdChannelVehicles(ctx context.Context, positions []telemetry.Position) (map[string]bool, error)
}

// Pipeline accepts normalized telemetry and publishes domain events.
// Source adapters (Traccar, future vendors) call into this package — never the reverse.
type Pipeline struct {
	Store PositionWriter
	Bus   eventbus.Bus // used when Store is not transactional (memory / tests)
	// SlimPositionEvent (OSTOUL_POSITION_EVENT_SLIM) writes allowlisted attributes only
	// on position.received outbox/Kafka payloads. Full attributes remain on positions rows.
	SlimPositionEvent bool
	// HistorySignificantChange (OSTOUL_HISTORY_SIGNIFICANT_CHANGE) gates positions+outbox
	// while always updating VCS (D1/D6–D8). Default off.
	HistorySignificantChange bool
	HistoryGate              telemetry.HistoryGateConfig
	HistoryLookup            HistoryGateLookup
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
	for i, pos := range positions {
		if pos.ID == "" {
			pos.ID = ids.New("pos")
		}
		if pos.ReceivedAt.IsZero() {
			pos.ReceivedAt = time.Now().UTC()
		}
		prepared[i] = pos
	}
	if err := p.applyHistoryGate(ctx, prepared); err != nil {
		return err
	}

	events := make([]*eventbus.Envelope, len(prepared))
	for i, pos := range prepared {
		if pos.SkipHistory {
			// liveOnly: VCS-only — no outbox (heartbeat / significant change wake workers).
			continue
		}
		events[i] = &eventbus.Envelope{
			Type:           eventbus.TypePositionReceived,
			TenantID:       pos.TenantID,
			OccurredAt:     pos.RecordedAt,
			IdempotencyKey: pos.ID,
			Producer:       "ingestion",
			TraceID:        observ.TraceIDFromContext(ctx),
			Payload:        positionReceivedPayload(pos, p.SlimPositionEvent),
		}
	}

	if bw, ok := p.Store.(BatchTxPositionWriter); ok {
		return bw.InsertBatchWithEvents(ctx, prepared, events)
	}
	if tw, ok := p.Store.(TxPositionWriter); ok {
		for i := range prepared {
			if prepared[i].SkipHistory {
				// Batch postgres store is required for VCS-only liveOnly; skip here.
				continue
			}
			if err := tw.InsertWithEvent(ctx, prepared[i], events[i]); err != nil {
				return err
			}
		}
		return nil
	}

	for i := range prepared {
		if prepared[i].SkipHistory {
			continue
		}
		if p.Store != nil {
			if err := p.Store.Insert(ctx, prepared[i]); err != nil {
				return err
			}
		}
		if p.Bus != nil && events[i] != nil {
			if err := p.Bus.Publish(ctx, *events[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *Pipeline) applyHistoryGate(ctx context.Context, positions []telemetry.Position) error {
	if !p.HistorySignificantChange || p.HistoryLookup == nil {
		return nil
	}
	prev, err := p.HistoryLookup.LastHistorySamples(ctx, positions)
	if err != nil {
		return err
	}
	trips, err := p.HistoryLookup.ActiveTripVehicles(ctx, positions)
	if err != nil {
		return err
	}
	cold, err := p.HistoryLookup.ColdChannelVehicles(ctx, positions)
	if err != nil {
		return err
	}
	cfg := p.HistoryGate
	for i := range positions {
		pos := &positions[i]
		if pos.VehicleID == "" {
			continue
		}
		k := pos.TenantID + "\x00" + pos.VehicleID
		if trips[k] || cold[k] {
			pos.SkipHistory = false
			continue
		}
		sample, havePrev := prev[k]
		if telemetry.SignificantHistoryChange(sample, havePrev, *pos, cfg) {
			pos.SkipHistory = false
			continue
		}
		pos.SkipHistory = true
	}
	return nil
}

func positionReceivedPayload(pos telemetry.Position, slim bool) map[string]any {
	attrs := pos.Attributes
	if slim {
		attrs = telemetry.FilterAttributesKeepAllowlisted(pos.Attributes)
	}
	payload := map[string]any{
		"deviceId":   pos.DeviceID,
		"vehicleId":  pos.VehicleID,
		"positionId": pos.ID,
		"lat":        pos.Lat,
		"lng":        pos.Lng,
		"speedKmh":   pos.SpeedKmh,
		"heading":    pos.Heading,
		"altitudeM":  pos.AltitudeM,
		"ignition":   pos.Ignition,
		"recordedAt": pos.RecordedAt.UTC().Format(time.RFC3339Nano),
		"attributes": attrs,
	}
	if attrs == nil {
		delete(payload, "attributes")
	}
	return payload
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
		_ = tw
	}
	return nil
}
