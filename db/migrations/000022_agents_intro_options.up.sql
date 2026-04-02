-- This migration makes the following changes:
-- 1. Adds a new column 'intro_options' of type JSONB to the 'agents' table, if it does not already exist.
ALTER TABLE agents
    ADD COLUMN IF NOT EXISTS intro_options JSONB NULL;

-- 2. Drops any existing constraint named 'agents_intro_options_is_array', 
--    which previously checked the format/type of 'intro_options', to avoid conflicts.
ALTER TABLE agents
    DROP CONSTRAINT IF EXISTS agents_intro_options_is_array;

-- 3. Adds a new constraint to the 'agents' table, ensuring that if 'intro_options' is not null,
--    then its value must be a JSON array (and not an object, string, etc).
ALTER TABLE agents
    ADD CONSTRAINT agents_intro_options_is_array
    CHECK (intro_options IS NULL OR jsonb_typeof(intro_options) = 'array');
