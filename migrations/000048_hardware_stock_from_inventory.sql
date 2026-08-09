-- +goose Up
-- DBs that already applied the old 000045 (inventory_warehouses / inventory_items / inventory_sims)
-- need this rename. Empty local stock tables are dropped; site-based hardware_stock_* is created.
-- Fresh installs already get hardware_stock_* from 000045; CREATE IF NOT EXISTS is safe.

DROP TABLE IF EXISTS inventory_sims;
DROP TABLE IF EXISTS inventory_items;
DROP TABLE IF EXISTS inventory_warehouses;

CREATE TABLE IF NOT EXISTS hardware_stock_items (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    site_id       TEXT NOT NULL REFERENCES sites (id),
    sku           TEXT NOT NULL DEFAULT '',
    model         TEXT NOT NULL DEFAULT '',
    serial        TEXT NOT NULL DEFAULT '',
    imei          TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'in_stock',
    device_id     TEXT REFERENCES devices (id),
    vehicle_id    TEXT REFERENCES vehicles (id),
    sim_id        TEXT,
    reserved_for  TEXT NOT NULL DEFAULT '',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS hardware_stock_items_tenant_status_idx
    ON hardware_stock_items (tenant_id, status, site_id);

CREATE UNIQUE INDEX IF NOT EXISTS hardware_stock_items_tenant_imei_uidx
    ON hardware_stock_items (tenant_id, imei)
    WHERE imei <> '';

CREATE UNIQUE INDEX IF NOT EXISTS hardware_stock_items_tenant_serial_uidx
    ON hardware_stock_items (tenant_id, serial)
    WHERE serial <> '';

CREATE TABLE IF NOT EXISTS hardware_stock_sims (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    site_id       TEXT NOT NULL REFERENCES sites (id),
    iccid         TEXT NOT NULL,
    msisdn        TEXT NOT NULL DEFAULT '',
    carrier       TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'in_stock',
    item_id       TEXT REFERENCES hardware_stock_items (id),
    device_id     TEXT REFERENCES devices (id),
    reserved_for  TEXT NOT NULL DEFAULT '',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS hardware_stock_sims_tenant_status_idx
    ON hardware_stock_sims (tenant_id, status, site_id);

CREATE UNIQUE INDEX IF NOT EXISTS hardware_stock_sims_tenant_iccid_uidx
    ON hardware_stock_sims (tenant_id, iccid);

-- +goose Down
DROP INDEX IF EXISTS hardware_stock_sims_tenant_iccid_uidx;
DROP INDEX IF EXISTS hardware_stock_sims_tenant_status_idx;
DROP TABLE IF EXISTS hardware_stock_sims;
DROP INDEX IF EXISTS hardware_stock_items_tenant_serial_uidx;
DROP INDEX IF EXISTS hardware_stock_items_tenant_imei_uidx;
DROP INDEX IF EXISTS hardware_stock_items_tenant_status_idx;
DROP TABLE IF EXISTS hardware_stock_items;
