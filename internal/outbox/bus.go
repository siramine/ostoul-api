package outbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// BusPublisher implements eventbus.Bus by writing to the outbox (no in-process fan-out).
type BusPublisher struct {
	Pool *pgxpool.Pool
}

func (b *BusPublisher) Publish(ctx context.Context, evt eventbus.Envelope) error {
	if evt.ID == "" {
		evt.ID = ids.New("evt")
	}
	if evt.OccurredAt.IsZero() {
		evt.OccurredAt = time.Now().UTC()
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	_, err = b.Pool.Exec(ctx, `
		INSERT INTO event_outbox (id, topic, payload, tenant_id, created_at)
		VALUES ($1, $2, $3, $4, now())`, evt.ID, string(evt.Type), raw, evt.TenantID)
	return err
}

func (b *BusPublisher) Subscribe(eventbus.Subscription) error { return nil }
func (b *BusPublisher) Close(context.Context) error           { return nil }
