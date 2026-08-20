-- +goose Up
-- COMP-10 dispatch intel v2: route cost basis + optional job quoted revenue.

ALTER TABLE dispatch_tenant_settings
    ADD COLUMN IF NOT EXISTS route_cost_per_km DOUBLE PRECISION NOT NULL DEFAULT 0;

ALTER TABLE jobs
    ADD COLUMN IF NOT EXISTS quoted_revenue DOUBLE PRECISION NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE jobs DROP COLUMN IF EXISTS quoted_revenue;
ALTER TABLE dispatch_tenant_settings DROP COLUMN IF EXISTS route_cost_per_km;
