CREATE TABLE IF NOT EXISTS agents_knowledge (
    id BIGSERIAL PRIMARY KEY,
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    compiled_history TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),
    UNIQUE (agent_id, user_id)
);

-- Optional index to speed lookup by (agent_id, user_id)
CREATE INDEX IF NOT EXISTS idx_agents_knowledge_agent_user ON agents_knowledge (agent_id, user_id);

