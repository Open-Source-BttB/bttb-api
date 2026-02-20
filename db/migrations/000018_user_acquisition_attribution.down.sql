ALTER TABLE email_hashes
    DROP COLUMN IF EXISTS acquisition_metadata,
    DROP COLUMN IF EXISTS acquisition_source;

ALTER TABLE users
    DROP COLUMN IF EXISTS confirmed_at,
    DROP COLUMN IF EXISTS acquisition_metadata,
    DROP COLUMN IF EXISTS acquisition_source;
