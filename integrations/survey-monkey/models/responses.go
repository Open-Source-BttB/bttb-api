package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"time"
)

type SurveyResponse struct {
	ID           int64           `json:"id"`
	UserEmail    string          `json:"user_email"`
	ResponseJSON json.RawMessage `json:"response_json"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

func GetSurveyResponseByEmail(email string) (*SurveyResponse, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_email, response_json, created_at, updated_at
		FROM sm_survey_responses
		WHERE user_email = $1
	`, email)
	var r SurveyResponse
	if err := row.Scan(&r.ID, &r.UserEmail, &r.ResponseJSON, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func UpsertSurveyResponseByEmail(email string, payload json.RawMessage) (*SurveyResponse, error) {
	row := db.DB.QueryRow(`
		INSERT INTO sm_survey_responses (user_email, response_json)
		VALUES ($1, $2)
		ON CONFLICT (user_email)
		DO UPDATE SET
			response_json = EXCLUDED.response_json,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`, email, payload)
	var r SurveyResponse
	r.UserEmail = email
	r.ResponseJSON = payload
	if err := row.Scan(&r.ID, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func SurveyResponseExists(email string) (bool, error) {
	row := db.DB.QueryRow(`
		SELECT 1 FROM sm_survey_responses WHERE user_email = $1
	`, email)
	var ok int
	if err := row.Scan(&ok); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return ok == 1, nil
}
