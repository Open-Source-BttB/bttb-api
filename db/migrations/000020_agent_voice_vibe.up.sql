CREATE TABLE IF NOT EXISTS agent_voices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_name VARCHAR(100) NOT NULL,
    code VARCHAR(100) NOT NULL,
    label VARCHAR(255) NOT NULL,
    supports_response BOOLEAN NOT NULL DEFAULT TRUE,
    supports_stt BOOLEAN NOT NULL DEFAULT FALSE,
    gender_hint VARCHAR(50),
    sample_audio_path TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_agent_voices_provider_code UNIQUE (provider_name, code)
);

CREATE TABLE IF NOT EXISTS agent_vibes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL UNIQUE,
    prompt TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agent_audio_profiles (
    agent_id UUID PRIMARY KEY REFERENCES agents(id) ON DELETE CASCADE,
    response_voice_id UUID REFERENCES agent_voices(id) ON DELETE SET NULL,
    stt_voice_id UUID REFERENCES agent_voices(id) ON DELETE SET NULL,
    vibe_text TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_agent_voices_provider_active
    ON agent_voices (provider_name, is_active);

INSERT INTO agent_voices (provider_name, code, label, supports_response, supports_stt, sample_audio_path)
VALUES
    ('openai', 'alloy', 'Alloy', TRUE, TRUE, NULL),
    ('openai', 'ash', 'Ash', TRUE, TRUE, NULL),
    ('openai', 'ballad', 'Ballad', TRUE, FALSE, NULL),
    ('openai', 'cedar', 'Cedar', TRUE, FALSE, NULL),
    ('openai', 'coral', 'Coral', TRUE, TRUE, NULL),
    ('openai', 'echo', 'Echo', TRUE, TRUE, NULL),
    ('openai', 'fable', 'Fable', FALSE, TRUE, NULL),
    ('openai', 'marin', 'Marin', TRUE, FALSE, NULL),
    ('openai', 'nova', 'Nova', FALSE, TRUE, NULL),
    ('openai', 'onyx', 'Onyx', FALSE, TRUE, NULL),
    ('openai', 'sage', 'Sage', TRUE, TRUE, NULL),
    ('openai', 'shimmer', 'Shimmer', TRUE, TRUE, NULL),
    ('openai', 'verse', 'Verse', TRUE, FALSE, NULL)
ON CONFLICT (provider_name, code) DO NOTHING;
