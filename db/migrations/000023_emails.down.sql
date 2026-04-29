-- Rollback emails admin module tables.

DROP TABLE IF EXISTS email_render_cache;
DROP TABLE IF EXISTS email_images;
DROP TABLE IF EXISTS email_schedule_runs;
DROP TABLE IF EXISTS email_sends;
DROP TABLE IF EXISTS email_recipient_lists;
DROP TABLE IF EXISTS email_list_addresses;
DROP TABLE IF EXISTS email_lists;
DROP TABLE IF EXISTS email_manual_recipients;
DROP TABLE IF EXISTS emails;

