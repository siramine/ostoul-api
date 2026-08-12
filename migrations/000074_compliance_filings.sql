-- +goose Up
-- IPC W5: compliance filing workflow (jurisdiction mileage package; no EDI).

CREATE TABLE IF NOT EXISTS compliance_filings (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL,
    period_start       DATE NOT NULL,
    period_end         DATE NOT NULL,
    status             TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'packaged', 'submitted', 'archived')),
    export_artifact_id TEXT,
    submitted_at       TIMESTAMPTZ,
    external_ref       TEXT NOT NULL DEFAULT '',
    notes              TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (period_end >= period_start)
);

CREATE INDEX IF NOT EXISTS compliance_filings_tenant_idx
    ON compliance_filings (tenant_id, period_start DESC, created_at DESC);

CREATE INDEX IF NOT EXISTS compliance_filings_tenant_status_idx
    ON compliance_filings (tenant_id, status);

-- +goose Down
DROP INDEX IF EXISTS compliance_filings_tenant_status_idx;
DROP INDEX IF EXISTS compliance_filings_tenant_idx;
DROP TABLE IF EXISTS compliance_filings;
