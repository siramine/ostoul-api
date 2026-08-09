-- +goose Up
-- Support tickets & SLA (Field Ops O3). No event bus / Kafka notification types.

CREATE TABLE IF NOT EXISTS support_tickets (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    subject            TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    severity           TEXT NOT NULL DEFAULT 'medium',
    status             TEXT NOT NULL DEFAULT 'open',
    assignee_user_id   TEXT NOT NULL DEFAULT '',
    vehicle_id         TEXT REFERENCES vehicles (id),
    device_id          TEXT REFERENCES devices (id),
    sla_due_at         TIMESTAMPTZ,
    resolved_at        TIMESTAMPTZ,
    created_by         TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS support_tickets_tenant_status_idx
    ON support_tickets (tenant_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS support_tickets_tenant_sla_idx
    ON support_tickets (tenant_id, sla_due_at)
    WHERE status IN ('open', 'in_progress', 'waiting');

CREATE TABLE IF NOT EXISTS support_ticket_notes (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    ticket_id        TEXT NOT NULL REFERENCES support_tickets (id) ON DELETE CASCADE,
    author_user_id   TEXT NOT NULL DEFAULT '',
    body             TEXT NOT NULL,
    internal         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS support_ticket_notes_ticket_idx
    ON support_ticket_notes (tenant_id, ticket_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS support_ticket_notes_ticket_idx;
DROP TABLE IF EXISTS support_ticket_notes;
DROP INDEX IF EXISTS support_tickets_tenant_sla_idx;
DROP INDEX IF EXISTS support_tickets_tenant_status_idx;
DROP TABLE IF EXISTS support_tickets;
