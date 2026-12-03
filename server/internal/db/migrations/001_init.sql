-- CSDesk core schema (PostgreSQL)

CREATE TABLE IF NOT EXISTS cs_agents (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    skill      TEXT NOT NULL DEFAULT 'general',
    online     BOOLEAN NOT NULL DEFAULT FALSE,
    load_count INTEGER NOT NULL DEFAULT 0,
    max_load   INTEGER NOT NULL DEFAULT 5,
    last_seen  BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sessions (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL,
    user_name     TEXT NOT NULL DEFAULT '',
    stage         TEXT NOT NULL DEFAULT 'agent',
    skill         TEXT NOT NULL DEFAULT 'general',
    cs_id         TEXT NOT NULL DEFAULT '',
    cs_name       TEXT NOT NULL DEFAULT '',
    summary       TEXT NOT NULL DEFAULT '',
    tags          TEXT[] NOT NULL DEFAULT '{}',
    created_at    BIGINT NOT NULL,
    updated_at    BIGINT NOT NULL,
    closed_at     BIGINT NOT NULL DEFAULT 0,
    message_count INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_sessions_updated ON sessions (updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_sessions_stage ON sessions (stage);

CREATE TABLE IF NOT EXISTS messages (
    id         TEXT PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    from_id    TEXT NOT NULL DEFAULT '',
    from_role  TEXT NOT NULL DEFAULT '',
    from_name  TEXT NOT NULL DEFAULT '',
    content    TEXT NOT NULL DEFAULT '',
    ts         BIGINT NOT NULL,
    source     TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_messages_session_ts ON messages (session_id, ts);

CREATE TABLE IF NOT EXISTS queue_items (
    session_id  TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    pos         BIGSERIAL,
    enqueued_at BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_queue_pos ON queue_items (pos);

CREATE TABLE IF NOT EXISTS knowledge_docs (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    category   TEXT NOT NULL DEFAULT 'general',
    content    TEXT NOT NULL DEFAULT '',
    tags       TEXT[] NOT NULL DEFAULT '{}',
    updated_at BIGINT NOT NULL,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE INDEX IF NOT EXISTS idx_kb_updated ON knowledge_docs (updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_kb_enabled ON knowledge_docs (enabled);
