-- Anonymous guest trial chat support (isolated from chat_conversations)

CREATE TABLE IF NOT EXISTS guest_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ip_address TEXT NOT NULL,
    exchange_count INTEGER NOT NULL DEFAULT 0,
    tokens_used INTEGER NOT NULL DEFAULT 0,
    total_exchanges INTEGER NOT NULL DEFAULT 0,
    total_tokens_used INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMP NOT NULL,
    last_active_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_guest_sessions_ip_created ON guest_sessions (ip_address, created_at);
CREATE INDEX IF NOT EXISTS idx_guest_sessions_expires ON guest_sessions (expires_at);

-- Preserved after session row is deleted (purge, claim, etc.) for admin reporting.
CREATE TABLE IF NOT EXISTS guest_session_usage_archive (
    session_id UUID PRIMARY KEY,
    ip_address TEXT NOT NULL,
    exchange_count INTEGER NOT NULL,
    tokens_used INTEGER NOT NULL,
    total_exchanges INTEGER NOT NULL,
    total_tokens_used INTEGER NOT NULL,
    created_at TIMESTAMP NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    last_active_at TIMESTAMP NOT NULL,
    archived_at TIMESTAMP NOT NULL DEFAULT NOW(),
    archived_reason TEXT NOT NULL DEFAULT 'purge'
);

CREATE INDEX IF NOT EXISTS idx_guest_session_usage_archive_archived
    ON guest_session_usage_archive (archived_at DESC);

CREATE INDEX IF NOT EXISTS idx_guest_session_usage_archive_ip
    ON guest_session_usage_archive (ip_address, archived_at DESC);

CREATE TABLE IF NOT EXISTS guest_chat_conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    guest_session_id UUID NOT NULL REFERENCES guest_sessions(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE SET NULL,
    name TEXT,
    metadata JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_guest_chat_conversations_session_agent
    ON guest_chat_conversations (guest_session_id, agent_id);

CREATE INDEX IF NOT EXISTS idx_guest_chat_conversations_updated
    ON guest_chat_conversations (updated_at);

CREATE TABLE IF NOT EXISTS guest_chat_messages (
    id BIGSERIAL PRIMARY KEY,
    guest_conversation_id UUID NOT NULL REFERENCES guest_chat_conversations(id) ON DELETE CASCADE,
    role VARCHAR(255) NOT NULL,
    content TEXT,
    images JSONB,
    tool_calls JSONB,
    tool_result JSONB,
    metadata JSONB,
    error TEXT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_guest_chat_messages_conversation_created
    ON guest_chat_messages (guest_conversation_id, created_at);

-- Singleton row: tunable guest trial limits (admin UI).
CREATE TABLE IF NOT EXISTS guest_session_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    token_cookie TEXT NOT NULL DEFAULT 'guest_token',
    max_exchanges INTEGER NOT NULL DEFAULT 3,
    max_tokens INTEGER NOT NULL DEFAULT 2000,
    max_sessions_per_ip INTEGER NOT NULL DEFAULT 2,
    session_ttl_hours INTEGER NOT NULL DEFAULT 24,
    purge_after_hours INTEGER NOT NULL DEFAULT 48,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

INSERT INTO guest_session_settings (id)
VALUES (1)
ON CONFLICT (id) DO NOTHING;

-- Default demo agent for anonymous trial chat (alias type=agent, alias=demo).
DO $$
DECLARE
    v_agent_id UUID;
BEGIN
    IF EXISTS (
        SELECT 1 FROM aliases WHERE type = 'agent' AND alias = 'demo'
    ) THEN
        RETURN;
    END IF;

    INSERT INTO agents (
        creator_id,
        name,
        description,
        personality,
        intro,
        is_stock,
        is_public,
        is_marketplace
    ) VALUES (
        NULL,
        'Demo Assistant',
        'Try the app before you sign up. This agent is used for anonymous trial conversations.',
        'You are a friendly demo assistant. You help visitors understand how the product works. Keep answers concise and welcoming. Do not ask for or store personal data. When appropriate, suggest creating an account to continue with full features.',
        'Hello! Welcome to the trial. Ask me a question to see how this works.',
        TRUE,
        TRUE,
        FALSE
    )
    RETURNING id INTO v_agent_id;

    INSERT INTO aliases (type, alias, entity_id)
    VALUES ('agent', 'demo', v_agent_id::text);
END $$;
