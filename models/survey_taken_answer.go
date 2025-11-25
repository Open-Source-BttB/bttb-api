package models

import (
	"bttb/db"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

type SurveyTakenAnswer struct {
	ID                     int       `json:"id"`
	SurveyTakenID          string    `json:"survey_taken_id"`
	SurveyQuestionID       int       `json:"survey_question_id"`
	SurveyQuestionOptionID []int     `json:"survey_question_option_id,omitempty"`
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

	var optionParam interface{}
	var answerParam sql.NullString

	if len(optionIDs) > 0 {
		// Use pq.Array for INT[] column
		optionParam = pq.Array(optionIDs)
		answerParam = sql.NullString{Valid: false}
	} else if answerText != nil && *answerText != "" {
		// NULL for option array when storing text answer
		optionParam = nil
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
	a.SurveyQuestionOptionID = optionIDs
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

// ListSurveyTakenAnswers gets all answers for a survey taken
func ListSurveyTakenAnswers(surveyTakenID string) ([]SurveyTakenAnswer, error) {
	rows, err := db.DB.Query(`
		SELECT id, survey_taken_id, survey_question_id, survey_question_option_id, answer_text, answered_at, created_at, updated_at
		FROM survey_taken_answers
		WHERE survey_taken_id = $1
		ORDER BY survey_question_id ASC
	`, surveyTakenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	answers := []SurveyTakenAnswer{}
	for rows.Next() {
		var a SurveyTakenAnswer
		var optionIDs pq.Int32Array
		var answerText sql.NullString
		if err := rows.Scan(&a.ID, &a.SurveyTakenID, &a.SurveyQuestionID, &optionIDs, &answerText, &a.AnsweredAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		// Convert pq.Int32Array to []int
		if len(optionIDs) > 0 {
			a.SurveyQuestionOptionID = make([]int, len(optionIDs))
			for i, v := range optionIDs {
				a.SurveyQuestionOptionID[i] = int(v)
			}
		} else {
			a.SurveyQuestionOptionID = []int{}
		}
		if answerText.Valid {
			a.AnswerText = &answerText.String
		}
		answers = append(answers, a)
	}
	return answers, nil
}
