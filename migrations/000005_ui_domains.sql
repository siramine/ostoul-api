-- +goose Up
CREATE TABLE IF NOT EXISTS drivers (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    name        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'off-duty',
    vehicle_plate TEXT NOT NULL DEFAULT '',
    phone       TEXT NOT NULL DEFAULT '',
    license     TEXT NOT NULL DEFAULT 'valid',
    safety      INT NOT NULL DEFAULT 0,
    last_trip   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS drivers_tenant_idx ON drivers(tenant_id);

CREATE TABLE IF NOT EXISTS assets (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL,
    name             TEXT NOT NULL,
    type             TEXT NOT NULL DEFAULT '',
    plate            TEXT NOT NULL DEFAULT '',
    assigned_vehicle TEXT NOT NULL DEFAULT '',
    site             TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS assets_tenant_idx ON assets(tenant_id);

CREATE TABLE IF NOT EXISTS vehicle_classes (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    name          TEXT NOT NULL,
    capacity      TEXT NOT NULL DEFAULT '',
    fuel_type     TEXT NOT NULL DEFAULT '',
    marker_color  TEXT NOT NULL DEFAULT '',
    vehicle_count INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS vehicle_classes_tenant_idx ON vehicle_classes(tenant_id);

CREATE TABLE IF NOT EXISTS vehicle_groups (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    name          TEXT NOT NULL,
    parent        TEXT NOT NULL DEFAULT '',
    manager       TEXT NOT NULL DEFAULT '',
    vehicle_count INT NOT NULL DEFAULT 0,
    region        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS vehicle_groups_tenant_idx ON vehicle_groups(tenant_id);

CREATE TABLE IF NOT EXISTS co_driver_pairs (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL,
    primary_driver TEXT NOT NULL,
    co_driver      TEXT NOT NULL,
    vehicle        TEXT NOT NULL DEFAULT '',
    effective_from TEXT NOT NULL DEFAULT '',
    effective_to   TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS co_driver_pairs_tenant_idx ON co_driver_pairs(tenant_id);

CREATE TABLE IF NOT EXISTS work_orders (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    vehicle   TEXT NOT NULL DEFAULT '',
    type      TEXT NOT NULL DEFAULT '',
    priority  TEXT NOT NULL DEFAULT 'Medium',
    due       TEXT NOT NULL DEFAULT '',
    assignee  TEXT NOT NULL DEFAULT '',
    status    TEXT NOT NULL DEFAULT 'open',
    cost      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS work_orders_tenant_idx ON work_orders(tenant_id);

CREATE TABLE IF NOT EXISTS sites (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL,
    name             TEXT NOT NULL,
    type             TEXT NOT NULL DEFAULT 'depot',
    address          TEXT NOT NULL DEFAULT '',
    city             TEXT NOT NULL DEFAULT '',
    contact          TEXT NOT NULL DEFAULT '',
    vehicles_present INT NOT NULL DEFAULT 0,
    hours            TEXT NOT NULL DEFAULT '',
    x                DOUBLE PRECISION NOT NULL DEFAULT 50,
    y                DOUBLE PRECISION NOT NULL DEFAULT 50
);
CREATE INDEX IF NOT EXISTS sites_tenant_idx ON sites(tenant_id);

CREATE TABLE IF NOT EXISTS compliance_docs (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    entity      TEXT NOT NULL,
    entity_type TEXT NOT NULL DEFAULT 'vehicle',
    doc         TEXT NOT NULL,
    expiry      TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'valid'
);
CREATE INDEX IF NOT EXISTS compliance_docs_tenant_idx ON compliance_docs(tenant_id);

CREATE TABLE IF NOT EXISTS ifta_crossings (
    id         TEXT PRIMARY KEY,
    tenant_id  TEXT NOT NULL,
    plate      TEXT NOT NULL,
    from_juris TEXT NOT NULL DEFAULT '',
    to_juris   TEXT NOT NULL DEFAULT '',
    date       TEXT NOT NULL DEFAULT '',
    odo        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ifta_crossings_tenant_idx ON ifta_crossings(tenant_id);

CREATE TABLE IF NOT EXISTS webhooks (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    name          TEXT NOT NULL,
    endpoint      TEXT NOT NULL DEFAULT '',
    events        TEXT NOT NULL DEFAULT '',
    active        BOOLEAN NOT NULL DEFAULT true,
    success_rate  DOUBLE PRECISION NOT NULL DEFAULT 100,
    last_delivery TEXT NOT NULL DEFAULT '',
    deliveries    INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS webhooks_tenant_idx ON webhooks(tenant_id);

CREATE TABLE IF NOT EXISTS device_models (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL,
    name            TEXT NOT NULL,
    manufacturer    TEXT NOT NULL DEFAULT '',
    protocol        TEXT NOT NULL DEFAULT '',
    decoder         TEXT NOT NULL DEFAULT '',
    capabilities    TEXT NOT NULL DEFAULT '',
    firmware_compat TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS device_models_tenant_idx ON device_models(tenant_id);

CREATE TABLE IF NOT EXISTS firmware_releases (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    version   TEXT NOT NULL,
    model     TEXT NOT NULL DEFAULT '',
    rollout   TEXT NOT NULL DEFAULT 'draft',
    size      TEXT NOT NULL DEFAULT '',
    released  TEXT NOT NULL DEFAULT '',
    notes     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS firmware_releases_tenant_idx ON firmware_releases(tenant_id);

CREATE TABLE IF NOT EXISTS ota_campaigns (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    name      TEXT NOT NULL,
    model     TEXT NOT NULL DEFAULT '',
    firmware  TEXT NOT NULL DEFAULT '',
    targets   INT NOT NULL DEFAULT 0,
    progress  INT NOT NULL DEFAULT 0,
    success   INT NOT NULL DEFAULT 0,
    failed    INT NOT NULL DEFAULT 0,
    status    TEXT NOT NULL DEFAULT 'scheduled',
    created_by TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ota_campaigns_tenant_idx ON ota_campaigns(tenant_id);

CREATE TABLE IF NOT EXISTS org_users (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    name        TEXT NOT NULL,
    email       TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT 'Dispatcher',
    status      TEXT NOT NULL DEFAULT 'active',
    mfa         BOOLEAN NOT NULL DEFAULT false,
    last_active TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS org_users_tenant_idx ON org_users(tenant_id);

CREATE TABLE IF NOT EXISTS api_keys (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    name      TEXT NOT NULL,
    prefix    TEXT NOT NULL DEFAULT '',
    scopes    TEXT NOT NULL DEFAULT '',
    created   TEXT NOT NULL DEFAULT '',
    last_used TEXT NOT NULL DEFAULT '',
    status    TEXT NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS api_keys_tenant_idx ON api_keys(tenant_id);

CREATE TABLE IF NOT EXISTS audit_entries (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    actor     TEXT NOT NULL DEFAULT '',
    action    TEXT NOT NULL DEFAULT '',
    entity    TEXT NOT NULL DEFAULT '',
    time      TEXT NOT NULL DEFAULT '',
    ip        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS audit_entries_tenant_idx ON audit_entries(tenant_id);

CREATE TABLE IF NOT EXISTS feature_flags (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    name        TEXT NOT NULL,
    env         TEXT NOT NULL DEFAULT 'prod',
    enabled     BOOLEAN NOT NULL DEFAULT false,
    rollout_pct INT NOT NULL DEFAULT 0,
    owner       TEXT NOT NULL DEFAULT '',
    updated     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS feature_flags_tenant_idx ON feature_flags(tenant_id);

CREATE TABLE IF NOT EXISTS gdpr_requests (
    id        TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    type      TEXT NOT NULL DEFAULT 'export',
    subject   TEXT NOT NULL DEFAULT '',
    status    TEXT NOT NULL DEFAULT 'queued',
    requested TEXT NOT NULL DEFAULT '',
    due       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS gdpr_requests_tenant_idx ON gdpr_requests(tenant_id);

CREATE TABLE IF NOT EXISTS sso_connections (
    id       TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    name     TEXT NOT NULL,
    protocol TEXT NOT NULL DEFAULT 'oidc',
    status   TEXT NOT NULL DEFAULT 'active',
    domain   TEXT NOT NULL DEFAULT '',
    last_sync TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS sso_connections_tenant_idx ON sso_connections(tenant_id);

-- +goose Down
DROP TABLE IF EXISTS sso_connections;
DROP TABLE IF EXISTS gdpr_requests;
DROP TABLE IF EXISTS feature_flags;
DROP TABLE IF EXISTS audit_entries;
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS org_users;
DROP TABLE IF EXISTS ota_campaigns;
DROP TABLE IF EXISTS firmware_releases;
DROP TABLE IF EXISTS device_models;
DROP TABLE IF EXISTS webhooks;
DROP TABLE IF EXISTS ifta_crossings;
DROP TABLE IF EXISTS compliance_docs;
DROP TABLE IF EXISTS sites;
DROP TABLE IF EXISTS work_orders;
DROP TABLE IF EXISTS co_driver_pairs;
DROP TABLE IF EXISTS vehicle_groups;
DROP TABLE IF EXISTS vehicle_classes;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS drivers;
