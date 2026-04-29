-- Emails admin module + reusable recipient lists.
-- Adds:
-- - emails (campaigns)
-- - email_manual_recipients (mode=manual)
-- - email_lists, email_list_addresses (reusable lists)
-- - email_recipient_lists (M:N attach lists to campaigns)
-- - email_sends (durable outbox / delivery attempts)
-- - email_schedule_runs (dispatcher idempotency ledger)
-- - email_images (S3 uploads)
-- - email_render_cache (daily cache for LLM-rendered blocks)

CREATE TABLE IF NOT EXISTS emails (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    description TEXT NULL,
    subject TEXT NOT NULL,
    recipients_mode TEXT NOT NULL CHECK (recipients_mode IN ('manual','all','list')),
    blocks JSONB NOT NULL DEFAULT '[]'::jsonb,
    schedule JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_daily_email BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL CHECK (status IN ('draft','scheduled','sent','active')),
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    last_sent_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT emails_blocks_is_array CHECK (jsonb_typeof(blocks) = 'array'),
    CONSTRAINT emails_schedule_is_object CHECK (jsonb_typeof(schedule) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_emails_status ON emails(status);
CREATE INDEX IF NOT EXISTS idx_emails_updated_at_desc ON emails(updated_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_emails_one_daily ON emails(is_daily_email) WHERE is_daily_email = TRUE;

CREATE TABLE IF NOT EXISTS email_manual_recipients (
    email_id UUID NOT NULL REFERENCES emails(id) ON DELETE CASCADE,
    address TEXT NOT NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (email_id, address)
);

CREATE TABLE IF NOT EXISTS email_lists (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    description TEXT NULL,
    created_by_user_id UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS email_list_addresses (
    email_list_id UUID NOT NULL REFERENCES email_lists(id) ON DELETE CASCADE,
    address TEXT NOT NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (email_list_id, address)
);

CREATE INDEX IF NOT EXISTS idx_email_list_addresses_address ON email_list_addresses(address);

CREATE TABLE IF NOT EXISTS email_recipient_lists (
    email_id UUID NOT NULL REFERENCES emails(id) ON DELETE CASCADE,
    email_list_id UUID NOT NULL REFERENCES email_lists(id) ON DELETE CASCADE,
    attached_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (email_id, email_list_id)
);

CREATE INDEX IF NOT EXISTS idx_email_recipient_lists_list_id ON email_recipient_lists(email_list_id);

CREATE TABLE IF NOT EXISTS email_sends (
    id BIGSERIAL PRIMARY KEY,
    email_id UUID NOT NULL REFERENCES emails(id) ON DELETE CASCADE,
    fire_at TIMESTAMPTZ NOT NULL,
    user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    to_address TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending','sending','sent','failed','bounced')),
    attempts INT NOT NULL DEFAULT 0,
    provider_id TEXT NULL,
    error TEXT NULL,
    locked_at TIMESTAMPTZ NULL,
    sent_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (email_id, fire_at, to_address)
);

CREATE INDEX IF NOT EXISTS idx_email_sends_email_id ON email_sends(email_id);
-- Partial index to accelerate SKIP LOCKED claim
CREATE INDEX IF NOT EXISTS idx_email_sends_pending_fire_at ON email_sends(fire_at) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS email_schedule_runs (
    id BIGSERIAL PRIMARY KEY,
    email_id UUID NOT NULL REFERENCES emails(id) ON DELETE CASCADE,
    fire_at TIMESTAMPTZ NOT NULL,
    recipients_count INT NOT NULL DEFAULT 0,
    succeeded INT NOT NULL DEFAULT 0,
    failed INT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ NULL,
    UNIQUE (email_id, fire_at)
);

CREATE TABLE IF NOT EXISTS email_images (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    url TEXT NOT NULL,
    storage_key TEXT NOT NULL,
    filename TEXT NULL,
    mime_type TEXT NULL,
    byte_size INT NULL,
    uploaded_by UUID NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS email_render_cache (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    template_key TEXT NOT NULL,
    cache_date DATE NOT NULL,
    rendered_html TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, template_key, cache_date)
);

