-- Lead conversion /签约结果 fields (manual control + audit).
ALTER TABLE lead_users
    ADD COLUMN IF NOT EXISTS convert_result TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS convert_note TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS signed_at BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS ended_at BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS period_amount DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deposit DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS convert_by TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS convert_at BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_lead_users_convert_result
    ON lead_users(convert_result);

-- Normalize empty / unknown to pending.
UPDATE lead_users
SET convert_result = 'pending'
WHERE convert_result IS NULL OR convert_result = '';
