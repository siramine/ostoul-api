-- +goose Up
-- Dev seed: Atlas Transport + dispatcher (password: password)
INSERT INTO tenants (id, name, plan) VALUES ('org_atlas', 'Atlas Transport', 'Enterprise')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, email, name, password_hash, status) VALUES (
    'user_dispatcher',
    'dispatcher@atlas-transport.ma',
    'Amine Kaabouch',
    '$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu',
    'active'
) ON CONFLICT (id) DO NOTHING;

INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
    ('org_atlas', 'user_dispatcher', 'Dispatcher')
ON CONFLICT DO NOTHING;

INSERT INTO alert_rules (id, tenant_id, name, rule_type, threshold, active) VALUES
    ('rule_overspeed', 'org_atlas', 'Default overspeed', 'overspeed', 120, true)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM alert_rules WHERE id = 'rule_overspeed';
DELETE FROM tenant_memberships WHERE user_id = 'user_dispatcher';
DELETE FROM users WHERE id = 'user_dispatcher';
DELETE FROM tenants WHERE id = 'org_atlas';
