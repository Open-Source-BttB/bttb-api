-- Option 2: redefine `is_daily_email` as "suppress the default daily on the days
-- this email's own schedule fires". Multiple emails may now be flagged daily
-- (e.g. a Mon-Fri campaign plus a separate Sat-Sun campaign), and any one of them
-- firing today is enough to suppress the legacy default daily email for that day.
DROP INDEX IF EXISTS idx_emails_one_daily;
