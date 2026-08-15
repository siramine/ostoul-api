-- +goose Up
-- R3b: persist OSRM map-match geometry / distance on trip finalize (nullable).
ALTER TABLE trips
    ADD COLUMN IF NOT EXISTS matched_distance_km DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS matched_geometry JSONB;

COMMENT ON COLUMN trips.matched_distance_km IS 'OSRM /match road distance (km); written on trip complete when routing enabled';
COMMENT ON COLUMN trips.matched_geometry IS 'OSRM /match [[lng,lat],…] GeoJSON-style coords; written on trip complete when routing enabled';

-- +goose Down
ALTER TABLE trips
    DROP COLUMN IF EXISTS matched_geometry,
    DROP COLUMN IF EXISTS matched_distance_km;
