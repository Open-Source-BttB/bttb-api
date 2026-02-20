ALTER TABLE users
    ADD COLUMN IF NOT EXISTS acquisition_source TEXT,
    ADD COLUMN IF NOT EXISTS acquisition_metadata JSONB,
    ADD COLUMN IF NOT EXISTS confirmed_at TIMESTAMPTZ NULL;

-- Backfill existing users: treat them as confirmed at migration run time
UPDATE users SET confirmed_at = NOW() WHERE confirmed_at IS NULL;

ALTER TABLE email_hashes
    ADD COLUMN IF NOT EXISTS acquisition_source TEXT,
    ADD COLUMN IF NOT EXISTS acquisition_metadata JSONB;
