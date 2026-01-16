CREATE TABLE IF NOT EXISTS user_plevels (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    survey_id UUID NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    plevel VARCHAR(10) NOT NULL,
    computed_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_plevels_user_computed_at
    ON user_plevels (user_id, computed_at DESC);

CREATE INDEX IF NOT EXISTS idx_user_plevels_survey_computed_at
    ON user_plevels (survey_id, computed_at DESC);
