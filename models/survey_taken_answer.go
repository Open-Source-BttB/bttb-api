package models

import (
	"bttb/db"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type SurveyTakenAnswer struct {
	ID                     int       `json:"id"`
	SurveyTakenID          string    `json:"survey_taken_id"`
	SurveyQuestionID       int       `json:"survey_question_id"`
	SurveyQuestionOptionID *int      `json:"survey_question_option_id,omitempty"`
	AnswerText             *string   `json:"answer_text,omitempty"`
	AnsweredAt             time.Time `json:"answered_at"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// Upsert a survey answer, ensuring the question belongs to the survey of the take
func UpsertSurveyTakenAnswer(takeID string, questionID int, optionIDs []int, answerText *string) (*SurveyTakenAnswer, error) {
	// Validate question belongs to take's survey
	row := db.DB.QueryRow(`
		SELECT 1
		FROM survey_questions q
		JOIN survey_taken t ON t.survey_id = q.survey_id
		WHERE q.id = $1 AND t.id = $2
	`, questionID, takeID)
	var ok int
	if err := row.Scan(&ok); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("question does not belong to the survey for this take")
		}
		return nil, err
	}

	var optionParam sql.NullInt32
	var answerParam sql.NullString
	if len(optionIDs) == 1 {
		optionParam = sql.NullInt32{Int32: int32(optionIDs[0]), Valid: true}
		answerParam = sql.NullString{Valid: false}
	} else if len(optionIDs) > 1 {
		s := "["
		for i, id := range optionIDs {
			if i > 0 {
				s += ","
			}
			s += fmt.Sprintf("%d", id)
		}
		s += "]"
		answerParam = sql.NullString{String: s, Valid: true}
	} else if answerText != nil && *answerText != "" {
		answerParam = sql.NullString{String: *answerText, Valid: true}
	} else {
		return nil, errors.New("provide option_ids or answer_text")
	}

	row = db.DB.QueryRow(`
		INSERT INTO survey_taken_answers (survey_taken_id, survey_question_id, survey_question_option_id, answer_text)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (survey_taken_id, survey_question_id)
		DO UPDATE SET survey_question_option_id = EXCLUDED.survey_question_option_id,
			answer_text = EXCLUDED.answer_text,
			answered_at = NOW(),
			updated_at = NOW()
		RETURNING id, answered_at, created_at, updated_at
	`, takeID, questionID, optionParam, answerParam)
	var a SurveyTakenAnswer
	a.SurveyTakenID = takeID
	a.SurveyQuestionID = questionID
	if answerText != nil {
		a.AnswerText = answerText
	}
	if err := row.Scan(&a.ID, &a.AnsweredAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

// UpsertSurveyTakenAnswerMulti stores multiple selected option IDs as JSON in answer_text
// Deprecated: UpsertSurveyTakenAnswerMulti is kept temporarily for compatibility. Use UpsertSurveyTakenAnswer.
func UpsertSurveyTakenAnswerMulti(takeID string, questionID int, optionIDs []int) (*SurveyTakenAnswer, error) {
	return UpsertSurveyTakenAnswer(takeID, questionID, optionIDs, nil)
}
