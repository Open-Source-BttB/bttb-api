-- Drop in reverse dependency order: sm_surveys_to_agent references sm_organization_configs
DROP TABLE IF EXISTS sm_surveys_to_agent;
DROP TABLE IF EXISTS sm_survey_question_options;
DROP TABLE IF EXISTS sm_survey_questions;
DROP TABLE IF EXISTS sm_survey_responses;
DROP TABLE IF EXISTS sm_surveys;
DROP TABLE IF EXISTS sm_organization_configs;
