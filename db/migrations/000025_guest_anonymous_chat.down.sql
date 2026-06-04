-- Demo agent and alias (migration 000025 up) are intentionally not removed on revert.
-- Remove manually if needed after guest tables are dropped.

DROP TABLE IF EXISTS guest_chat_messages;
DROP TABLE IF EXISTS guest_chat_conversations;

DROP TABLE IF EXISTS guest_session_settings;

DROP INDEX IF EXISTS idx_guest_session_usage_archive_ip;
DROP INDEX IF EXISTS idx_guest_session_usage_archive_archived;
DROP TABLE IF EXISTS guest_session_usage_archive;

DROP INDEX IF EXISTS idx_guest_sessions_expires;
DROP INDEX IF EXISTS idx_guest_sessions_ip_created;

DROP TABLE IF EXISTS guest_sessions;
