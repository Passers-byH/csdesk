-- Ad-lead capture + CS group geo coordinates + cascade routing.
ALTER TABLE cs_groups
    ADD COLUMN IF NOT EXISTS lat DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS lng DOUBLE PRECISION NOT NULL DEFAULT 0;

-- Seed approximate mainland city anchors for demo groups (WGS84).
UPDATE cs_groups SET lat = 39.9042, lng = 116.4074 WHERE id = 'billing';   -- Beijing
UPDATE cs_groups SET lat = 31.2304, lng = 121.4737 WHERE id = 'product';  -- Shanghai
UPDATE cs_groups SET lat = 22.5431, lng = 114.0579 WHERE id = 'technical'; -- Shenzhen
UPDATE cs_groups SET lat = 23.1291, lng = 113.2644 WHERE id = 'general';  -- Guangzhou

ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS lead_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS phone TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS address TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_ip TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS user_lat DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS user_lng DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS route_group_ids TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS route_index INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS route_offered_at BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL DEFAULT '',
    updated_at BIGINT NOT NULL DEFAULT 0
);

INSERT INTO app_settings (key, value, updated_at) VALUES
    ('cascade_timeout_sec', '30', 0)
ON CONFLICT (key) DO NOTHING;
