-- +goose Up
-- School run-day + attendance (O12 S2). Driver board/arrive/depart/SOS; no phone GPS / push.

CREATE TABLE IF NOT EXISTS school_runs (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    assignment_id   TEXT NOT NULL REFERENCES school_route_assignments (id),
    route_id        TEXT NOT NULL REFERENCES school_routes (id),
    vehicle_id      TEXT NOT NULL DEFAULT '',
    driver_id       TEXT NOT NULL DEFAULT '',
    run_date        DATE NOT NULL,
    status          TEXT NOT NULL DEFAULT 'scheduled',
    started_at      TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    notes           TEXT NOT NULL DEFAULT '',
    sos_alert_id    TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (assignment_id, run_date)
);

CREATE INDEX IF NOT EXISTS school_runs_tenant_date_idx
    ON school_runs (tenant_id, run_date DESC, status);

CREATE INDEX IF NOT EXISTS school_runs_tenant_driver_date_idx
    ON school_runs (tenant_id, driver_id, run_date);

CREATE INDEX IF NOT EXISTS school_runs_tenant_route_idx
    ON school_runs (tenant_id, route_id);

CREATE TABLE IF NOT EXISTS school_run_stops (
    run_id       TEXT NOT NULL REFERENCES school_runs (id) ON DELETE CASCADE,
    stop_id      TEXT NOT NULL REFERENCES school_stops (id),
    tenant_id    TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    seq          INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'pending',
    arrived_at   TIMESTAMPTZ,
    departed_at  TIMESTAMPTZ,
    PRIMARY KEY (run_id, stop_id)
);

CREATE INDEX IF NOT EXISTS school_run_stops_tenant_run_idx
    ON school_run_stops (tenant_id, run_id, seq);

CREATE TABLE IF NOT EXISTS school_attendance (
    id                TEXT PRIMARY KEY,
    tenant_id         TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    run_id            TEXT NOT NULL REFERENCES school_runs (id) ON DELETE CASCADE,
    student_id        TEXT NOT NULL REFERENCES school_students (id),
    stop_id           TEXT NOT NULL REFERENCES school_stops (id),
    action            TEXT NOT NULL,
    source            TEXT NOT NULL DEFAULT 'driver_app',
    note              TEXT NOT NULL DEFAULT '',
    recorded_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    idempotency_key   TEXT NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS school_attendance_tenant_idem_uidx
    ON school_attendance (tenant_id, idempotency_key)
    WHERE idempotency_key <> '';

CREATE INDEX IF NOT EXISTS school_attendance_tenant_run_idx
    ON school_attendance (tenant_id, run_id, recorded_at DESC);

CREATE INDEX IF NOT EXISTS school_attendance_tenant_student_idx
    ON school_attendance (tenant_id, student_id, recorded_at DESC);

-- +goose Down
DROP INDEX IF EXISTS school_attendance_tenant_student_idx;
DROP INDEX IF EXISTS school_attendance_tenant_run_idx;
DROP INDEX IF EXISTS school_attendance_tenant_idem_uidx;
DROP TABLE IF EXISTS school_attendance;
DROP INDEX IF EXISTS school_run_stops_tenant_run_idx;
DROP TABLE IF EXISTS school_run_stops;
DROP INDEX IF EXISTS school_runs_tenant_route_idx;
DROP INDEX IF EXISTS school_runs_tenant_driver_date_idx;
DROP INDEX IF EXISTS school_runs_tenant_date_idx;
DROP TABLE IF EXISTS school_runs;
