package ratelimit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared is a Postgres-backed rate limiter for multi-replica deployments.
type Shared struct {
	Pool   *pgxpool.Pool
	Window time.Duration
	Max    int
	// Prefix namespaces buckets (e.g. "login:" vs "track:").
	Prefix string
	now    func() time.Time
}

// NewShared builds a shared limiter. Window/max defaults match New().
func NewShared(pool *pgxpool.Pool, window time.Duration, max int, prefix string) *Shared {
	if window <= 0 {
		window = time.Minute
	}
	if max <= 0 {
		max = 60
	}
	return &Shared{Pool: pool, Window: window, Max: max, Prefix: prefix, now: time.Now}
}

// Allow records a hit and returns false when the key is over the window max.
func (s *Shared) Allow(key string) bool {
	if s == nil || s.Pool == nil {
		return true
	}
	nowFn := s.now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	bucket := s.Prefix + key
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := s.Pool.Exec(ctx, `INSERT INTO rate_limit_hits (bucket, hit_at) VALUES ($1, $2)`, bucket, now)
	if err != nil {
		// Fail open on storage errors so auth/track stay available.
		return true
	}

	cutoff := now.Add(-s.Window)
	var count int
	err = s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM rate_limit_hits
		WHERE bucket = $1 AND hit_at > $2`, bucket, cutoff).Scan(&count)
	if err != nil {
		return true
	}

	// Opportunistic prune of expired hits for this bucket (and a global sweep occasionally).
	_, _ = s.Pool.Exec(ctx, `DELETE FROM rate_limit_hits WHERE bucket = $1 AND hit_at <= $2`, bucket, cutoff)
	if now.UnixNano()%32 == 0 {
		globalCutoff := now.Add(-2 * s.Window)
		_, _ = s.Pool.Exec(ctx, `DELETE FROM rate_limit_hits WHERE hit_at <= $1`, globalCutoff)
	}

	return count <= s.Max
}
