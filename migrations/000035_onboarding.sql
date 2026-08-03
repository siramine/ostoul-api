-- +goose Up
-- Guided tenant onboarding checklist progress.

CREATE TABLE IF NOT EXISTS onboarding_states (
    tenant_id  TEXT PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    version    INTEGER NOT NULL DEFAULT 1,
    steps      JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS onboarding_states;
