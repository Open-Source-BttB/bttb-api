package models

import (
	"bttb/db"
	"time"
)

type Survey struct {
	ID         int64     `json:"id"`
	SurveyID   string    `json:"survey_id"`
	SurveyName string    `json:"survey_name"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func UpsertSurvey(surveyID string, surveyName string) (*Survey, error) {
	row := db.DB.QueryRow(`
		INSERT INTO sm_surveys (survey_id, survey_name)
		VALUES ($1, $2)
		ON CONFLICT (survey_id)
		DO UPDATE SET
			survey_name = EXCLUDED.survey_name,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`, surveyID, surveyName)
	var s Survey
	s.SurveyID = surveyID
	s.SurveyName = surveyName
	if err := row.Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}
