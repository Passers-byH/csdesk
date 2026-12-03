-- Custom account roles (built on base user|cs|admin) for grouping seats.
CREATE TABLE IF NOT EXISTS app_roles (
    id         TEXT PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    base_role  TEXT NOT NULL DEFAULT 'cs', -- user | cs | admin
    group_id   TEXT NOT NULL DEFAULT 'general',
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at BIGINT NOT NULL DEFAULT 0
);

INSERT INTO app_roles (id, code, name, base_role, group_id, enabled, created_at) VALUES
    ('role-admin', 'admin', '管理员', 'admin', 'general', TRUE, 0),
    ('role-cs', 'cs', '客服', 'cs', 'general', TRUE, 0),
    ('role-user', 'user', '普通用户', 'user', 'general', TRUE, 0),
    ('role-cs-billing', 'cs_billing', '账单客服', 'cs', 'billing', TRUE, 0),
    ('role-cs-product', 'cs_product', '产品客服', 'cs', 'product', TRUE, 0),
    ('role-cs-technical', 'cs_technical', '技术客服', 'cs', 'technical', TRUE, 0),
    ('role-cs-general', 'cs_general', '综合客服', 'cs', 'general', TRUE, 0)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    base_role = EXCLUDED.base_role,
    group_id = EXCLUDED.group_id;

ALTER TABLE users ADD COLUMN IF NOT EXISTS role_id TEXT NOT NULL DEFAULT '';

UPDATE users SET role_id = 'role-admin' WHERE role = 'admin' AND (role_id = '' OR role_id IS NULL);
UPDATE users SET role_id = 'role-user' WHERE role = 'user' AND (role_id = '' OR role_id IS NULL);
UPDATE users SET role_id = 'role-cs-billing' WHERE role = 'cs' AND group_id = 'billing' AND (role_id = '' OR role_id IS NULL);
UPDATE users SET role_id = 'role-cs-product' WHERE role = 'cs' AND group_id = 'product' AND (role_id = '' OR role_id IS NULL);
UPDATE users SET role_id = 'role-cs-technical' WHERE role = 'cs' AND group_id = 'technical' AND (role_id = '' OR role_id IS NULL);
UPDATE users SET role_id = 'role-cs-general' WHERE role = 'cs' AND (group_id = 'general' OR group_id = '') AND (role_id = '' OR role_id IS NULL);

CREATE INDEX IF NOT EXISTS idx_users_role_id ON users (role_id);
CREATE INDEX IF NOT EXISTS idx_app_roles_base ON app_roles (base_role);
