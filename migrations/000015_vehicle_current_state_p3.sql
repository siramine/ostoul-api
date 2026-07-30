-- +goose Up
-- P3: canonical vehicle current-state derived from telemetry.

CREATE TABLE IF NOT EXISTS vehicle_current_state (
    vehicle_id       TEXT PRIMARY KEY REFERENCES vehicles (id) ON DELETE CASCADE,
    tenant_id        TEXT NOT NULL REFERENCES tenants (id),
    presence         TEXT NOT NULL DEFAULT 'offline',
    motion           TEXT NOT NULL DEFAULT 'parked',
    lat              DOUBLE PRECISION,
    lng              DOUBLE PRECISION,
    speed_kmh        DOUBLE PRECISION NOT NULL DEFAULT 0,
    ignition         BOOLEAN,
    heading          DOUBLE PRECISION NOT NULL DEFAULT 0,
    last_event_at    TIMESTAMPTZ,
    last_position_at TIMESTAMPTZ,
    last_online_at   TIMESTAMPTZ,
    stale_after      INTERVAL NOT NULL DEFAULT INTERVAL '3 minutes',
    override_status  TEXT NOT NULL DEFAULT '',
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS vehicle_current_state_tenant_presence_idx
    ON vehicle_current_state (tenant_id, presence);

CREATE INDEX IF NOT EXISTS vehicle_current_state_tenant_motion_idx
    ON vehicle_current_state (tenant_id, motion);

-- Seed rows for existing vehicles so overview joins are complete.
INSERT INTO vehicle_current_state (vehicle_id, tenant_id, presence, motion, override_status, updated_at)
SELECT
    v.id,
    v.tenant_id,
    CASE
        WHEN v.status IN ('maintenance', 'critical') THEN 'offline'
        WHEN v.status = 'offline' THEN 'offline'
        ELSE 'offline'
    END,
    CASE
        WHEN v.status IN ('moving', 'idling', 'parked') THEN v.status
        ELSE 'parked'
    END,
    CASE
        WHEN v.status IN ('maintenance', 'critical') THEN v.status
        ELSE ''
    END,
    v.updated_at
FROM vehicles v
ON CONFLICT (vehicle_id) DO NOTHING;

-- Mirror effective status onto vehicles so overview/list match current-state
-- (silent seed vehicles show offline, not seed "moving").
UPDATE vehicles v
SET status = CASE
    WHEN cs.override_status IN ('maintenance', 'critical') THEN cs.override_status
    WHEN cs.presence IN ('offline', 'stale') THEN 'offline'
    WHEN cs.motion IN ('moving', 'idling', 'parked') THEN cs.motion
    ELSE 'offline'
END,
updated_at = now()
FROM vehicle_current_state cs
WHERE v.id = cs.vehicle_id AND v.tenant_id = cs.tenant_id;

-- +goose Down
DROP INDEX IF EXISTS vehicle_current_state_tenant_motion_idx;
DROP INDEX IF EXISTS vehicle_current_state_tenant_presence_idx;
DROP TABLE IF EXISTS vehicle_current_state;
