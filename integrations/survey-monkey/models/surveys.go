package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type Survey struct {
	ID         int64      `json:"id"`
	SurveyID   string     `json:"survey_id"`
	SurveyName string     `json:"survey_name"`
	ModifiedAt *time.Time `json:"modified_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// UpsertSurvey inserts or updates a survey row. modifiedAt is the date the survey was last modified on the SurveyMonkey platform (optional).
func UpsertSurvey(surveyID string, surveyName string, modifiedAt *time.Time) (*Survey, error) {
	var modAt interface{}
	if modifiedAt != nil {
		modAt = *modifiedAt
	}
	row := db.DB.QueryRow(`
		INSERT INTO sm_surveys (survey_id, survey_name, modified_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (survey_id)
		DO UPDATE SET
			survey_name = EXCLUDED.survey_name,
			modified_at = COALESCE(EXCLUDED.modified_at, sm_surveys.modified_at),
			updated_at = NOW()
		RETURNING id, survey_id, survey_name, modified_at, created_at, updated_at
	`, surveyID, surveyName, modAt)
	var s Survey
	var modAtNull sql.NullTime
	if err := row.Scan(&s.ID, &s.SurveyID, &s.SurveyName, &modAtNull, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	if modAtNull.Valid {
		s.ModifiedAt = &modAtNull.Time
	}
	return &s, nil
}

// ListSurveysFromDB returns all surveys from sm_surveys ordered by survey_id.
func ListSurveysFromDB() ([]Survey, error) {
	rows, err := db.DB.Query(`
		SELECT id, survey_id, survey_name, modified_at, created_at, updated_at
		FROM sm_surveys
		ORDER BY survey_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Survey
	for rows.Next() {
		var s Survey
		var modAtNull sql.NullTime
		if err := rows.Scan(&s.ID, &s.SurveyID, &s.SurveyName, &modAtNull, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		if modAtNull.Valid {
			s.ModifiedAt = &modAtNull.Time
		}
		list = append(list, s)
	}
	return list, rows.Err()
}
