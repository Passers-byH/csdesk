-- Distinguish ads landing leads vs in-chat / auto-captured leads.
ALTER TABLE lead_users
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'chat';

UPDATE lead_users SET source = 'chat' WHERE source IS NULL OR source = '';

CREATE INDEX IF NOT EXISTS idx_lead_users_source_group
    ON lead_users(group_id, source);
