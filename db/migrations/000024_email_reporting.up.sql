ALTER TABLE emails
    ADD COLUMN IF NOT EXISTS internal BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_emails_internal ON emails(internal);

-- One row per _system:* internal email (dedupe + guard against concurrent seeding).
WITH ranked AS (
    SELECT e.id,
           ROW_NUMBER() OVER (
               PARTITION BY e.name
               ORDER BY (
                   SELECT COUNT(*)::bigint FROM email_sends s WHERE s.email_id = e.id
               ) DESC, e.created_at ASC
           ) AS rn
    FROM emails e
    WHERE e.name LIKE '_system:%'
)
DELETE FROM emails
WHERE id IN (SELECT id FROM ranked WHERE rn > 1);

UPDATE emails
SET internal = TRUE,
    updated_at = NOW()
WHERE name LIKE '_system:%'
  AND internal = FALSE;

CREATE UNIQUE INDEX IF NOT EXISTS idx_emails_system_name_unique
    ON emails(name)
    WHERE name LIKE '_system:%';

ALTER TABLE email_sends
    ADD COLUMN IF NOT EXISTS tracking_token UUID NOT NULL DEFAULT gen_random_uuid(),
    ADD COLUMN IF NOT EXISTS delivered_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS first_opened_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS last_opened_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS first_clicked_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS last_clicked_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS bounced_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS bounce_type TEXT NULL,
    ADD COLUMN IF NOT EXISTS bounce_subtype TEXT NULL,
    ADD COLUMN IF NOT EXISTS complained_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS complaint_type TEXT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_email_sends_tracking_token ON email_sends(tracking_token);
CREATE UNIQUE INDEX IF NOT EXISTS idx_email_sends_provider_id_not_null ON email_sends(provider_id) WHERE provider_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_email_sends_first_opened_at ON email_sends(first_opened_at) WHERE first_opened_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_email_sends_first_clicked_at ON email_sends(first_clicked_at) WHERE first_clicked_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_email_sends_delivered_at ON email_sends(delivered_at) WHERE delivered_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_email_sends_bounced_at ON email_sends(bounced_at) WHERE bounced_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_email_sends_complained_at ON email_sends(complained_at) WHERE complained_at IS NOT NULL;

-- Single URL catalog per tracked send (redirect + link reports).
-- For auth (magic-link) URLs, `url` stores the clean redirect path and `hash`
-- stores the magic-link hash separately; the full URL is reconstructed at click
-- time. This avoids exposing auth credentials in report endpoints.
CREATE TABLE IF NOT EXISTS email_tracking_links_lookup (
    token UUID NOT NULL,
    link_id SMALLINT NOT NULL,
    url TEXT NOT NULL,
    is_auth BOOLEAN NOT NULL DEFAULT FALSE,
    hash TEXT NULL,
    email_send_id BIGINT NOT NULL REFERENCES email_sends(id) ON DELETE CASCADE,
    email_id UUID NOT NULL REFERENCES emails(id) ON DELETE CASCADE,
    PRIMARY KEY (token, link_id)
);

CREATE INDEX IF NOT EXISTS idx_email_tracking_links_lookup_send_id ON email_tracking_links_lookup(email_send_id);
CREATE INDEX IF NOT EXISTS idx_email_tracking_links_lookup_email_id ON email_tracking_links_lookup(email_id);

CREATE TABLE IF NOT EXISTS email_events (
    id BIGSERIAL PRIMARY KEY,
    email_send_id BIGINT NULL REFERENCES email_sends(id) ON DELETE SET NULL,
    email_id UUID NULL REFERENCES emails(id) ON DELETE SET NULL,
    event_type TEXT NOT NULL CHECK (event_type IN (
        'send',
        'delivery',
        'bounce',
        'complaint',
        'reject',
        'open',
        'click',
        'rendering_failure',
        'delivery_delay'
    )),
    provider_id TEXT NULL,
    link_id SMALLINT NULL,
    user_agent TEXT NULL,
    ip INET NULL,
    payload JSONB NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_email_events_send_id ON email_events(email_send_id);
CREATE INDEX IF NOT EXISTS idx_email_events_email_type_time ON email_events(email_id, event_type, occurred_at);
CREATE INDEX IF NOT EXISTS idx_email_events_provider_id ON email_events(provider_id) WHERE provider_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_email_events_send_link_click
    ON email_events(email_send_id, link_id)
    WHERE event_type = 'click' AND link_id IS NOT NULL;
