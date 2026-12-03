-- Dedicated 留资用户 table with CS-group isolation.
CREATE TABLE IF NOT EXISTS lead_users (
    id          TEXT PRIMARY KEY,
    session_id  TEXT NOT NULL DEFAULT '',
    user_id     TEXT NOT NULL DEFAULT '',
    group_id    TEXT NOT NULL DEFAULT 'general',
    name        TEXT NOT NULL DEFAULT '',
    phone       TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    client_ip   TEXT NOT NULL DEFAULT '',
    user_lat    DOUBLE PRECISION NOT NULL DEFAULT 0,
    user_lng    DOUBLE PRECISION NOT NULL DEFAULT 0,
    stage       TEXT NOT NULL DEFAULT '',
    cs_id       TEXT NOT NULL DEFAULT '',
    cs_name     TEXT NOT NULL DEFAULT '',
    created_at  BIGINT NOT NULL DEFAULT 0,
    updated_at  BIGINT NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_lead_users_session
    ON lead_users(session_id) WHERE session_id <> '';

CREATE INDEX IF NOT EXISTS idx_lead_users_group
    ON lead_users(group_id);

CREATE INDEX IF NOT EXISTS idx_lead_users_phone_group
    ON lead_users(group_id, phone);

CREATE INDEX IF NOT EXISTS idx_lead_users_updated
    ON lead_users(updated_at DESC);

-- Backfill from existing session lead columns (one lead per session).
INSERT INTO lead_users (
    id, session_id, user_id, group_id, name, phone, address, client_ip,
    user_lat, user_lng, stage, cs_id, cs_name, created_at, updated_at
)
SELECT
    'lu_' || s.id,
    s.id,
    COALESCE(s.user_id, ''),
    COALESCE(NULLIF(s.group_id, ''), NULLIF(s.skill, ''), 'general'),
    COALESCE(NULLIF(s.lead_name, ''), NULLIF(s.user_name, ''), ''),
    COALESCE(s.phone, ''),
    COALESCE(s.address, ''),
    COALESCE(s.client_ip, ''),
    COALESCE(s.user_lat, 0),
    COALESCE(s.user_lng, 0),
    COALESCE(s.stage, ''),
    COALESCE(s.cs_id, ''),
    COALESCE(s.cs_name, ''),
    COALESCE(s.created_at, 0),
    COALESCE(s.updated_at, 0)
FROM sessions s
WHERE COALESCE(s.phone, '') <> ''
   OR COALESCE(s.lead_name, '') <> ''
   OR COALESCE(s.address, '') <> ''
   OR COALESCE(s.client_ip, '') <> ''
ON CONFLICT DO NOTHING;
