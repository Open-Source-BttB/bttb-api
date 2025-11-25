-- Drop the foreign key constraint if it exists
ALTER TABLE survey_taken_answers 
    DROP CONSTRAINT IF EXISTS survey_taken_answers_survey_question_option_id_fkey;

ALTER TABLE survey_taken_answers 
    ALTER COLUMN survey_question_option_id TYPE INT[] USING 
    CASE 
        WHEN survey_question_option_id IS NULL THEN NULL
        ELSE ARRAY[survey_question_option_id]
    END;

