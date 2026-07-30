-- +goose Up
-- P1: tenant_id columns for outbox, DLQ, and Traccar webhook audit.

ALTER TABLE event_outbox
    ADD COLUMN IF NOT EXISTS tenant_id TEXT NOT NULL DEFAULT '';

UPDATE event_outbox
SET tenant_id = COALESCE(payload->>'tenantId', '')
WHERE tenant_id = '';

CREATE INDEX IF NOT EXISTS event_outbox_tenant_created_idx
    ON event_outbox (tenant_id, created_at);

ALTER TABLE event_dlq
    ADD COLUMN IF NOT EXISTS tenant_id TEXT NOT NULL DEFAULT '';

UPDATE event_dlq
SET tenant_id = COALESCE(payload->>'tenantId', '')
WHERE tenant_id = '';

CREATE INDEX IF NOT EXISTS event_dlq_tenant_created_idx
    ON event_dlq (tenant_id, created_at DESC);

ALTER TABLE traccar_webhook_audit
    ADD COLUMN IF NOT EXISTS tenant_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS traccar_webhook_audit_tenant_idx
    ON traccar_webhook_audit (tenant_id, received_at DESC);

-- +goose Down
DROP INDEX IF EXISTS traccar_webhook_audit_tenant_idx;
ALTER TABLE traccar_webhook_audit DROP COLUMN IF EXISTS tenant_id;

DROP INDEX IF EXISTS event_dlq_tenant_created_idx;
ALTER TABLE event_dlq DROP COLUMN IF EXISTS tenant_id;

DROP INDEX IF EXISTS event_outbox_tenant_created_idx;
ALTER TABLE event_outbox DROP COLUMN IF EXISTS tenant_id;
