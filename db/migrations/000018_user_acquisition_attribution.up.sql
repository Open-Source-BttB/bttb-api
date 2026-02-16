ALTER TABLE users
    ADD COLUMN IF NOT EXISTS acquisition_source TEXT,
    ADD COLUMN IF NOT EXISTS acquisition_metadata JSONB;

ALTER TABLE email_hashes
    ADD COLUMN IF NOT EXISTS acquisition_source TEXT,
    ADD COLUMN IF NOT EXISTS acquisition_metadata JSONB;
