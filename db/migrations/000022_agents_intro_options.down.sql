ALTER TABLE agents
    DROP CONSTRAINT IF EXISTS agents_intro_options_is_array;

ALTER TABLE agents
    DROP COLUMN IF EXISTS intro_options;
