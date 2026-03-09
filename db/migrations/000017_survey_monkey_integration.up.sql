DROP TABLE IF EXISTS survey_monkey_response_items;
DROP TABLE IF EXISTS survey_monkey_responses;
DROP TABLE IF EXISTS survey_monkey_config;

CREATE TABLE IF NOT EXISTS sm_surveys (
    id BIGSERIAL PRIMARY KEY,
    survey_id TEXT NOT NULL UNIQUE,
    survey_name TEXT NOT NULL,
    modified_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sm_survey_questions (
    id BIGSERIAL PRIMARY KEY,
    sms_id TEXT NOT NULL REFERENCES sm_surveys(survey_id) ON DELETE CASCADE,
    question_id TEXT NOT NULL,
    question_text TEXT,
    position INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (sms_id, question_id)
);

CREATE TABLE IF NOT EXISTS sm_survey_question_options (
    id BIGSERIAL PRIMARY KEY,
    smq_id BIGINT NOT NULL REFERENCES sm_survey_questions(id) ON DELETE CASCADE,
    option_id TEXT NOT NULL,
    option_text TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (smq_id, option_id)
);

CREATE TABLE IF NOT EXISTS sm_survey_responses (
    id BIGSERIAL PRIMARY KEY,
    user_email TEXT NOT NULL,
    survey_id TEXT NOT NULL,
    response_id TEXT NOT NULL,
    response_json JSONB NOT NULL,
    captured_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_email, survey_id, response_id)
);

CREATE TABLE IF NOT EXISTS sm_credentials (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NULL,
    access_token TEXT NOT NULL,
    api_base_url TEXT NOT NULL DEFAULT 'https://api.surveymonkey.com/v3',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_verified_at TIMESTAMPTZ NULL,
    last_verify_error TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Survey Monkey survey → agent relationship (one survey per agent; a survey can be attached to multiple agents).
-- credential_id links to sm_credentials; survey_id NULL when credential is linked but no survey selected yet; meta is JSON for dynamic settings (e.g. button_label for email).
CREATE TABLE IF NOT EXISTS sm_surveys_to_agent (
    agent_id UUID NOT NULL PRIMARY KEY REFERENCES agents(id) ON DELETE CASCADE,
    survey_id TEXT NULL,
    credential_id BIGINT NULL REFERENCES sm_credentials(id) ON DELETE SET NULL,
    meta JSONB NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sm_surveys_to_agent_survey_id ON sm_surveys_to_agent (survey_id);
CREATE INDEX IF NOT EXISTS idx_sm_surveys_to_agent_credential_id ON sm_surveys_to_agent (credential_id);
CREATE INDEX IF NOT EXISTS idx_sm_credentials_active ON sm_credentials (is_active);
