-- +goose Up
-- TSO S0: daily chunks for positions hypertable (safer compress/drop at ≥100 pos/s).
-- Prior default after create_hypertable was typically 7 days.

SELECT set_chunk_time_interval('positions', INTERVAL '1 day');

-- +goose Down
SELECT set_chunk_time_interval('positions', INTERVAL '7 days');
