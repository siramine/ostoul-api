-- +goose Up
-- O13 FS3: field-service SLA breach/rescue events (durable clocks + report).

CREATE TABLE IF NOT EXISTS field_service_sla_events (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    job_id       TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL, -- breached | rescued
    sla_due_at   TIMESTAMPTZ,
    alert_id     TEXT NOT NULL DEFAULT '',
    dedupe_key   TEXT NOT NULL,
    occurred_at  TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT field_service_sla_events_kind_chk CHECK (kind IN ('breached', 'rescued')),
    UNIQUE (tenant_id, dedupe_key)
);

CREATE INDEX IF NOT EXISTS field_service_sla_events_tenant_occurred_idx
    ON field_service_sla_events (tenant_id, occurred_at DESC);

CREATE INDEX IF NOT EXISTS field_service_sla_events_tenant_job_idx
    ON field_service_sla_events (tenant_id, job_id, kind);

-- +goose Down
DROP INDEX IF EXISTS field_service_sla_events_tenant_job_idx;
DROP INDEX IF EXISTS field_service_sla_events_tenant_occurred_idx;
DROP TABLE IF EXISTS field_service_sla_events;
