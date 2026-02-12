package models

import (
	"bttb/db"
	"time"
)

type SurveyQuestion struct {
	ID           int64     `json:"id"`
	SurveyID     string    `json:"survey_id"`
	QuestionID   string    `json:"question_id"`
	QuestionText string    `json:"question_text"`
	Position     *int      `json:"position"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SurveyQuestionOption struct {
	ID         int64     `json:"id"`
	QuestionID int64     `json:"question_id"`
	OptionID   string    `json:"option_id"`
	OptionText string    `json:"option_text"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func UpsertSurveyQuestion(surveyID string, questionID string, questionText string, position *int) (*SurveyQuestion, error) {
	row := db.DB.QueryRow(`
		INSERT INTO sm_survey_questions (sms_id, question_id, question_text, position)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (sms_id, question_id)
		DO UPDATE SET
			question_text = EXCLUDED.question_text,
			position = EXCLUDED.position,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`, surveyID, questionID, questionText, position)
	var q SurveyQuestion
	q.SurveyID = surveyID
	q.QuestionID = questionID
	q.QuestionText = questionText
	q.Position = position
	if err := row.Scan(&q.ID, &q.CreatedAt, &q.UpdatedAt); err != nil {
		return nil, err
	}
	return &q, nil
}

func ReplaceSurveyQuestionOptions(questionDBID int64, options []SurveyQuestionOption) error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if _, err = tx.Exec(`DELETE FROM sm_survey_question_options WHERE smq_id = $1`, questionDBID); err != nil {
		return err
	}

	for _, option := range options {
		if _, err = tx.Exec(`
			INSERT INTO sm_survey_question_options (smq_id, option_id, option_text)
			VALUES ($1, $2, $3)
			ON CONFLICT (smq_id, option_id)
			DO UPDATE SET
				option_text = EXCLUDED.option_text,
				updated_at = NOW()
		`, questionDBID, option.OptionID, option.OptionText); err != nil {
			return err
		}
	}

	return tx.Commit()
}
