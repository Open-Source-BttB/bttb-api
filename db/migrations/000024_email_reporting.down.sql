DROP INDEX IF EXISTS idx_email_events_send_link_click;
DROP INDEX IF EXISTS idx_email_events_provider_id;
DROP INDEX IF EXISTS idx_email_events_email_type_time;
DROP INDEX IF EXISTS idx_email_events_send_id;
DROP TABLE IF EXISTS email_events;

DROP INDEX IF EXISTS idx_email_tracking_links_lookup_email_id;
DROP INDEX IF EXISTS idx_email_tracking_links_lookup_send_id;
DROP TABLE IF EXISTS email_tracking_links_lookup;

DROP INDEX IF EXISTS idx_email_sends_complained_at;
DROP INDEX IF EXISTS idx_email_sends_bounced_at;
DROP INDEX IF EXISTS idx_email_sends_delivered_at;
DROP INDEX IF EXISTS idx_email_sends_first_clicked_at;
DROP INDEX IF EXISTS idx_email_sends_first_opened_at;
DROP INDEX IF EXISTS idx_email_sends_provider_id_not_null;
DROP INDEX IF EXISTS idx_email_sends_tracking_token;

ALTER TABLE email_sends
    DROP COLUMN IF EXISTS complaint_type,
    DROP COLUMN IF EXISTS complained_at,
    DROP COLUMN IF EXISTS bounce_subtype,
    DROP COLUMN IF EXISTS bounce_type,
    DROP COLUMN IF EXISTS bounced_at,
    DROP COLUMN IF EXISTS last_clicked_at,
    DROP COLUMN IF EXISTS first_clicked_at,
    DROP COLUMN IF EXISTS last_opened_at,
    DROP COLUMN IF EXISTS first_opened_at,
    DROP COLUMN IF EXISTS delivered_at,
    DROP COLUMN IF EXISTS tracking_token;

DROP INDEX IF EXISTS idx_emails_system_name_unique;
DROP INDEX IF EXISTS idx_emails_internal;
ALTER TABLE emails
    DROP COLUMN IF EXISTS internal;
