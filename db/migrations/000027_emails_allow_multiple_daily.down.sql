-- Revert to the single-daily-email rule. NOTE: this will fail if more than one
-- email currently has is_daily_email = TRUE; demote the extras before rolling back.
CREATE UNIQUE INDEX IF NOT EXISTS idx_emails_one_daily ON emails(is_daily_email) WHERE is_daily_email = TRUE;
