-- +goose Up
-- School / passenger transport registry (O12 S1). No run-day / mobile / events.

CREATE TABLE IF NOT EXISTS school_students (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    first_name    TEXT NOT NULL,
    last_name     TEXT NOT NULL,
    external_ref  TEXT NOT NULL DEFAULT '',
    grade         TEXT NOT NULL DEFAULT '',
    class_name    TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'active',
    medical_notes TEXT NOT NULL DEFAULT '',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS school_students_tenant_name_idx
    ON school_students (tenant_id, lower(last_name), lower(first_name));

CREATE INDEX IF NOT EXISTS school_students_tenant_status_idx
    ON school_students (tenant_id, status);

CREATE TABLE IF NOT EXISTS school_guardians (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    email              TEXT NOT NULL DEFAULT '',
    phone              TEXT NOT NULL DEFAULT '',
    notify_email       BOOLEAN NOT NULL DEFAULT true,
    notify_sms         BOOLEAN NOT NULL DEFAULT false,
    notify_push        BOOLEAN NOT NULL DEFAULT true,
    notes              TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS school_guardians_tenant_name_idx
    ON school_guardians (tenant_id, lower(name));

CREATE TABLE IF NOT EXISTS school_guardian_links (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    student_id    TEXT NOT NULL REFERENCES school_students (id) ON DELETE CASCADE,
    guardian_id   TEXT NOT NULL REFERENCES school_guardians (id) ON DELETE CASCADE,
    relationship  TEXT NOT NULL DEFAULT 'guardian',
    primary_contact BOOLEAN NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (student_id, guardian_id)
);

CREATE INDEX IF NOT EXISTS school_guardian_links_tenant_student_idx
    ON school_guardian_links (tenant_id, student_id);

CREATE INDEX IF NOT EXISTS school_guardian_links_tenant_guardian_idx
    ON school_guardian_links (tenant_id, guardian_id);

CREATE TABLE IF NOT EXISTS school_routes (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    code          TEXT NOT NULL DEFAULT '',
    direction     TEXT NOT NULL DEFAULT 'outbound',
    active        BOOLEAN NOT NULL DEFAULT true,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS school_routes_tenant_name_idx
    ON school_routes (tenant_id, name);

CREATE TABLE IF NOT EXISTS school_stops (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    route_id      TEXT NOT NULL REFERENCES school_routes (id) ON DELETE CASCADE,
    seq           INTEGER NOT NULL DEFAULT 0,
    name          TEXT NOT NULL,
    site_id       TEXT NOT NULL DEFAULT '',
    lat           DOUBLE PRECISION,
    lng           DOUBLE PRECISION,
    window_start  TEXT NOT NULL DEFAULT '',
    window_end    TEXT NOT NULL DEFAULT '',
    geofence_id   TEXT NOT NULL DEFAULT '',
    radius_m      INTEGER NOT NULL DEFAULT 50,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS school_stops_route_seq_idx
    ON school_stops (tenant_id, route_id, seq);

CREATE TABLE IF NOT EXISTS school_stop_passengers (
    stop_id     TEXT NOT NULL REFERENCES school_stops (id) ON DELETE CASCADE,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    student_id  TEXT NOT NULL REFERENCES school_students (id) ON DELETE CASCADE,
    PRIMARY KEY (stop_id, student_id)
);

CREATE INDEX IF NOT EXISTS school_stop_passengers_student_idx
    ON school_stop_passengers (tenant_id, student_id);

CREATE TABLE IF NOT EXISTS school_route_assignments (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    route_id      TEXT NOT NULL REFERENCES school_routes (id),
    vehicle_id    TEXT NOT NULL DEFAULT '',
    driver_id     TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'active',
    effective_from DATE,
    effective_to   DATE,
    notes         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS school_route_assignments_tenant_status_idx
    ON school_route_assignments (tenant_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS school_route_assignments_tenant_route_idx
    ON school_route_assignments (tenant_id, route_id);

CREATE INDEX IF NOT EXISTS school_route_assignments_tenant_vehicle_idx
    ON school_route_assignments (tenant_id, vehicle_id);

CREATE TABLE IF NOT EXISTS school_tenant_settings (
    tenant_id              TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    position_source        TEXT NOT NULL DEFAULT 'hybrid',
    precision_m            INTEGER NOT NULL DEFAULT 50,
    share_medical_with_driver BOOLEAN NOT NULL DEFAULT false,
    auto_board             BOOLEAN NOT NULL DEFAULT false,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS school_tenant_settings;
DROP INDEX IF EXISTS school_route_assignments_tenant_vehicle_idx;
DROP INDEX IF EXISTS school_route_assignments_tenant_route_idx;
DROP INDEX IF EXISTS school_route_assignments_tenant_status_idx;
DROP TABLE IF EXISTS school_route_assignments;
DROP INDEX IF EXISTS school_stop_passengers_student_idx;
DROP TABLE IF EXISTS school_stop_passengers;
DROP INDEX IF EXISTS school_stops_route_seq_idx;
DROP TABLE IF EXISTS school_stops;
DROP INDEX IF EXISTS school_routes_tenant_name_idx;
DROP TABLE IF EXISTS school_routes;
DROP INDEX IF EXISTS school_guardian_links_tenant_guardian_idx;
DROP INDEX IF EXISTS school_guardian_links_tenant_student_idx;
DROP TABLE IF EXISTS school_guardian_links;
DROP INDEX IF EXISTS school_guardians_tenant_name_idx;
DROP TABLE IF EXISTS school_guardians;
DROP INDEX IF EXISTS school_students_tenant_status_idx;
DROP INDEX IF EXISTS school_students_tenant_name_idx;
DROP TABLE IF EXISTS school_students;
