-- Customer-service groups (座席分组). Existing skill values are reused as group ids.
CREATE TABLE IF NOT EXISTS cs_groups (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL DEFAULT 0
);

INSERT INTO cs_groups (id, name, sort_order, created_at) VALUES
    ('billing', '账单组', 10, 0),
    ('product', '产品组', 20, 0),
    ('technical', '技术组', 30, 0),
    ('general', '综合组', 40, 0)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, sort_order = EXCLUDED.sort_order;

ALTER TABLE cs_agents ADD COLUMN IF NOT EXISTS group_id TEXT NOT NULL DEFAULT 'general';
ALTER TABLE users ADD COLUMN IF NOT EXISTS group_id TEXT NOT NULL DEFAULT 'general';
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS group_id TEXT NOT NULL DEFAULT 'general';

UPDATE cs_agents SET group_id = skill WHERE group_id = 'general' AND skill <> '' AND skill <> 'general';
UPDATE cs_agents SET group_id = skill WHERE skill = 'general';
UPDATE users SET group_id = COALESCE(NULLIF(skill, ''), 'general') WHERE group_id = 'general' OR group_id IS NULL OR group_id = '';
UPDATE sessions SET group_id = COALESCE(NULLIF(skill, ''), 'general') WHERE group_id = 'general' OR group_id = '';

CREATE INDEX IF NOT EXISTS idx_cs_agents_group ON cs_agents (group_id);
CREATE INDEX IF NOT EXISTS idx_sessions_group ON sessions (group_id);
CREATE INDEX IF NOT EXISTS idx_users_group ON users (group_id);
