-- Per-assistant-reply output cap for guest trial chat (separate from session token budget).
ALTER TABLE guest_session_settings
    ADD COLUMN IF NOT EXISTS max_output_tokens INTEGER NOT NULL DEFAULT 512;
