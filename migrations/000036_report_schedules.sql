-- +goose Up
-- Scheduled executive reports.

CREATE TABLE IF NOT EXISTS report_schedules (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    cadence       TEXT NOT NULL DEFAULT 'weekly',
    timezone      TEXT NOT NULL DEFAULT 'Africa/Casablanca',
    day_of_week   INTEGER NOT NULL DEFAULT 1,
    hour_local    INTEGER NOT NULL DEFAULT 8,
    locale        TEXT NOT NULL DEFAULT 'en',
    recipients    JSONB NOT NULL DEFAULT '[]',
    include_pdf   BOOLEAN NOT NULL DEFAULT false,
    active        BOOLEAN NOT NULL DEFAULT true,
    created_by    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_run_at   TIMESTAMPTZ,
    next_run_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS report_schedules_due_idx
    ON report_schedules (active, next_run_at)
    WHERE active;

CREATE INDEX IF NOT EXISTS report_schedules_tenant_idx
    ON report_schedules (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS report_runs (
    id           TEXT PRIMARY KEY,
    schedule_id  TEXT NOT NULL REFERENCES report_schedules (id) ON DELETE CASCADE,
    tenant_id    TEXT NOT NULL REFERENCES tenants (id),
    status       TEXT NOT NULL DEFAULT 'queued',
    period_start TIMESTAMPTZ,
    period_end   TIMESTAMPTZ,
    subject      TEXT NOT NULL DEFAULT '',
    html_body    TEXT NOT NULL DEFAULT '',
    artifact_key TEXT NOT NULL DEFAULT '',
    error        TEXT NOT NULL DEFAULT '',
    started_at   TIMESTAMPTZ,
    finished_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS report_runs_tenant_idx
    ON report_runs (tenant_id, created_at DESC);

CREATE INDEX IF NOT EXISTS report_runs_schedule_idx
    ON report_runs (schedule_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS report_runs_schedule_idx;
DROP INDEX IF EXISTS report_runs_tenant_idx;
DROP TABLE IF EXISTS report_runs;
DROP INDEX IF EXISTS report_schedules_tenant_idx;
DROP INDEX IF EXISTS report_schedules_due_idx;
DROP TABLE IF EXISTS report_schedules;
