-- +goose Up
-- COMP-13 customer portal polish: tenant portal defaults + proof pack templates.

CREATE TABLE IF NOT EXISTS tenant_portal_settings (
    tenant_id              TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    visibility_hours       INTEGER NOT NULL DEFAULT 72,
    location_precision_m   INTEGER NOT NULL DEFAULT 200,
    show_pod               BOOLEAN NOT NULL DEFAULT true,
    show_vehicle_approx    BOOLEAN NOT NULL DEFAULT true,
    show_customer_name     BOOLEAN NOT NULL DEFAULT true,
    show_eta_window        BOOLEAN NOT NULL DEFAULT true,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS field_service_proof_pack_templates (
    id                     TEXT PRIMARY KEY,
    tenant_id              TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name                   TEXT NOT NULL,
    locale                 TEXT NOT NULL DEFAULT 'en',
    is_default             BOOLEAN NOT NULL DEFAULT false,
    include_branding       BOOLEAN NOT NULL DEFAULT true,
    include_customer       BOOLEAN NOT NULL DEFAULT true,
    include_reference      BOOLEAN NOT NULL DEFAULT true,
    include_priority       BOOLEAN NOT NULL DEFAULT false,
    include_pod_notes      BOOLEAN NOT NULL DEFAULT true,
    include_pod_geo        BOOLEAN NOT NULL DEFAULT false,
    include_summary_pdf    BOOLEAN NOT NULL DEFAULT true,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS field_service_proof_pack_templates_tenant_idx
    ON field_service_proof_pack_templates (tenant_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS field_service_proof_pack_templates_one_default_uidx
    ON field_service_proof_pack_templates (tenant_id)
    WHERE is_default = true;

CREATE INDEX IF NOT EXISTS tracking_link_views_tenant_at_idx
    ON tracking_link_views (tenant_id, viewed_at DESC);

-- +goose Down
DROP INDEX IF EXISTS tracking_link_views_tenant_at_idx;
DROP INDEX IF EXISTS field_service_proof_pack_templates_one_default_uidx;
DROP INDEX IF EXISTS field_service_proof_pack_templates_tenant_idx;
DROP TABLE IF EXISTS field_service_proof_pack_templates;
DROP TABLE IF EXISTS tenant_portal_settings;
