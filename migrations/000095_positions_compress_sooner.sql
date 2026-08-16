-- +goose Up
-- P1-1: compress positions chunks sooner (7d → 3d).
-- 3d sits beyond Traccar history retain (default 2d) and typical late-fix /
-- backfill windows so inserts rarely target already-compressed chunks.
-- Removing the policy does not decompress existing chunks; the new job will
-- compress eligible 3d–7d chunks on its next runs. Optional one-shot
-- compress_chunk batches are ops-only (see docs/deploy.md §9.2).

SELECT remove_compression_policy('positions', if_exists => TRUE);
SELECT add_compression_policy('positions', INTERVAL '3 days', if_not_exists => TRUE);

-- +goose Down
SELECT remove_compression_policy('positions', if_exists => TRUE);
SELECT add_compression_policy('positions', INTERVAL '7 days', if_not_exists => TRUE);
