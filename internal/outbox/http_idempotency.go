package outbox

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolIdempotency claims HTTP Idempotency-Key values via processed_events.
type PoolIdempotency struct {
	Pool *pgxpool.Pool
}

func (p *PoolIdempotency) Claim(ctx context.Context, consumer, key string) (bool, error) {
	if p == nil || p.Pool == nil {
		return true, nil
	}
	return ClaimIdempotency(ctx, p.Pool, consumer, key)
}
