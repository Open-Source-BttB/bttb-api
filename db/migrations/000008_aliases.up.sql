CREATE TABLE IF NOT EXISTS aliases (
    id SERIAL PRIMARY KEY,
    type VARCHAR(50) NOT NULL,
    alias VARCHAR(255) NOT NULL,
    entity_id TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    CHECK (type IN ('survey', 'agent'))
);

-- Helpful index for lookups by (type, alias)
CREATE INDEX IF NOT EXISTS idx_aliases_type_alias ON aliases (type, alias);

