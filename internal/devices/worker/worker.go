package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
)

const ConsumerDevices = "devices"

// PresenceWorker applies device.online / device.offline to the devices table.
type PresenceWorker struct {
	Pool *pgxpool.Pool
}

func (w *PresenceWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeDeviceOnline, eventbus.TypeDeviceOffline:
	default:
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerDevices, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	deviceID, _ := evt.Payload["deviceId"].(string)
	if deviceID == "" {
		return nil
	}
	state := devices.StateOffline
	if evt.Type == eventbus.TypeDeviceOnline {
		state = devices.StateOnline
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	_, err = w.Pool.Exec(ctx, `
		UPDATE devices SET state=$3, last_message_at=$4
		WHERE id=$1 AND tenant_id=$2`, deviceID, evt.TenantID, state, at)
	return err
}
