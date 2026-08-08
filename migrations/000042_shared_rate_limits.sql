-- +goose Up
-- Shared rate-limit hits for multi-replica login / public tracking (Postgres, no Redis).

CREATE TABLE IF NOT EXISTS rate_limit_hits (
    bucket  TEXT NOT NULL,
    hit_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS rate_limit_hits_bucket_hit_at_idx
    ON rate_limit_hits (bucket, hit_at);

-- +goose Down
DROP INDEX IF EXISTS rate_limit_hits_bucket_hit_at_idx;
DROP TABLE IF EXISTS rate_limit_hits;
