-- Alter the column type back from INT[] to INT
-- Take the first element of the array, or NULL if array is empty/null
ALTER TABLE survey_taken_answers 
    ALTER COLUMN survey_question_option_id TYPE INT USING 
    CASE 
        WHEN survey_question_option_id IS NULL OR array_length(survey_question_option_id, 1) IS NULL THEN NULL
        ELSE survey_question_option_id[1]
    END;

-- Re-add the foreign key constraint
ALTER TABLE survey_taken_answers 
    ADD CONSTRAINT survey_taken_answers_survey_question_option_id_fkey 
    FOREIGN KEY (survey_question_option_id) 
    REFERENCES survey_question_options(id) 
    ON DELETE SET NULL;

