ALTER TABLE ai_models
    ADD COLUMN IF NOT EXISTS override_parameters JSONB NOT NULL DEFAULT '{}'::jsonb;
