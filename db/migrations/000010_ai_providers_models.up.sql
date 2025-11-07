-- ai_providers: providers like openai, anthropic, etc.
CREATE TABLE IF NOT EXISTS ai_providers (
    id SERIAL PRIMARY KEY,
    provider_name TEXT UNIQUE NOT NULL,
    parameters JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ai_models: concrete models available for a provider
CREATE TABLE IF NOT EXISTS ai_models (
    id SERIAL PRIMARY KEY,
    ai_provider_id INTEGER NOT NULL REFERENCES ai_providers(id) ON DELETE RESTRICT,
    model_name TEXT NOT NULL,
    model_id TEXT NOT NULL,
    description TEXT,
    config_params TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ai_models_model_id_unique UNIQUE (model_id),
    CONSTRAINT ai_models_provider_model_unique UNIQUE (ai_provider_id, model_id)
);

-- Optional per-model configuration instances (platform default or per-agent)
-- agent_id NULL row represents the platform default
CREATE TABLE IF NOT EXISTS ai_model_configs (
    id SERIAL PRIMARY KEY,
    ai_model_id INTEGER NOT NULL REFERENCES ai_models(id) ON DELETE CASCADE,
    agent_id UUID NULL REFERENCES agents(id) ON DELETE CASCADE,
    name TEXT,
    parameters JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ai_model_configs_unique_per_agent UNIQUE (agent_id, is_active)
);